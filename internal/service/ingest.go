package service

import (
	"fmt"
	"strings"
	"time"

	"memoryd/internal/model"
)

func (s *Service) Ingest(req model.IngestRequest) (*model.IngestResult, error) {
	if req.Operator == "" {
		return nil, errValidation("operator is required")
	}
	source := req.Source
	if source == "" {
		if req.PackageID != "" {
			source = "import"
		} else {
			source = "session"
		}
	}
	if source != "session" && source != "import" {
		return nil, errValidation("source must be session or import")
	}
	if source == "session" && req.SessionID == "" {
		return nil, errValidation("session_id is required")
	}
	if source == "import" && req.PackageID == "" {
		return nil, errValidation("package_id is required")
	}
	if len(req.Memories) == 0 {
		return nil, errValidation("memories cannot be empty")
	}
	if req.CapturedAt.IsZero() {
		req.CapturedAt = s.clock()
	}
	req.CapturedAt = req.CapturedAt.UTC()

	var result *model.IngestResult
	err := s.store.Update(func(st *model.State) error {
		now := s.clock()
		version := st.AdvanceVersion()
		scopeID := req.SessionID
		if source == "import" {
			scopeID = req.PackageID
		}
		scope := model.PurgeScope{}
		if source == "session" {
			scope.SessionIDs = []string{req.SessionID}
		} else {
			scope.PackageIDs = []string{req.PackageID}
		}
		receipt := s.startReceipt(st, version, source+"_ingest", req.Operator, scope)
		result = &model.IngestResult{Receipt: receipt}

		locationKind := "session"
		if source == "import" {
			locationKind = "import_package"
		}
		for i, input := range req.Memories {
			path := fmt.Sprintf("memories[%d]", i)
			loc := s.resurrectionBlock(st, input, source, path)
			if loc != nil {
				loc.Kind = locationKind
				loc.ID = scopeID
				loc.SessionID = req.SessionID
				loc.PackageID = req.PackageID
				loc.Version = req.OriginVersion
				result.Blocked = append(result.Blocked, *loc)
				continue
			}
			for _, sourceID := range input.DerivedFrom {
				if st.Tombstones[sourceID] != nil {
					reason := "tombstone_derived_reference"
					detail := "derived_from source is deleted"
					loc := &model.BlockedLocation{
						Kind: locationKind, ID: scopeID, Path: path + ".derived_from",
						MemoryID: input.ID, SessionID: req.SessionID, PackageID: req.PackageID,
						Version: req.OriginVersion, Reason: reason, Detail: detail,
					}
					result.Blocked = append(result.Blocked, *loc)
					loc = nil
					break
				}
			}
			if len(result.Blocked) > 0 && result.Blocked[len(result.Blocked)-1].Path == path+".derived_from" {
				continue
			}

			if existing := st.Memories[input.ID]; existing != nil {
				if existing.Status == model.MemoryDeleted {
					continue
				}
				if input.Version < existing.Version {
					result.SkippedStale = append(result.SkippedStale, input.ID)
					continue
				}
				incomingKey := input.OriginKey
				if incomingKey == "" {
					incomingKey = originKey(input.Kind, input.Content)
				}
				if input.Version == existing.Version && incomingKey == existing.OriginKey {
					continue
				}
				if input.Version == existing.Version {
					loc := &model.BlockedLocation{
						Kind: locationKind, ID: scopeID, Path: path, Field: "version",
						MemoryID: input.ID, SessionID: req.SessionID, PackageID: req.PackageID,
						Version: input.Version, Reason: "version_conflict",
						Detail: fmt.Sprintf("version %d already exists with different content", input.Version),
					}
					result.Blocked = append(result.Blocked, *loc)
					continue
				}
				existing.Content = input.Content
				existing.Kind = input.Kind
				existing.Version = input.Version
				existing.OriginKey = incomingKey
				existing.OriginSource = source
				existing.OriginVersion = req.OriginVersion
				existing.CapturedAt = &req.CapturedAt
				existing.UpdatedAt = now
				result.Accepted = append(result.Accepted, existing.ID)
				continue
			}
			memory := s.memoryFromInput(input, source, now, input.Version)
			memory.OriginVersion = req.OriginVersion
			memory.CapturedAt = &req.CapturedAt
			if source == "session" {
				memory.SessionID = req.SessionID
			} else {
				memory.PackageID = req.PackageID
			}
			st.Memories[memory.ID] = memory
			result.Accepted = append(result.Accepted, memory.ID)
		}

		for i, input := range req.References {
			path := fmt.Sprintf("references[%d]", i)
			if st.Tombstones[input.SourceMemoryID] != nil || st.Tombstones[input.DerivedMemoryID] != nil {
				loc := &model.BlockedLocation{
					Kind: locationKind, ID: scopeID, Path: path, ReferenceID: input.ID,
					MemoryID: input.SourceMemoryID, SessionID: req.SessionID, PackageID: req.PackageID,
					Version: req.OriginVersion, Reason: "tombstone_derived_reference",
					Detail: "reference still points at a deleted memory",
				}
				result.Blocked = append(result.Blocked, *loc)
				continue
			}
			if st.Memories[input.SourceMemoryID] == nil {
				loc := &model.BlockedLocation{
					Kind: locationKind, ID: scopeID, Path: path, ReferenceID: input.ID,
					MemoryID: input.SourceMemoryID, SessionID: req.SessionID, PackageID: req.PackageID,
					Version: req.OriginVersion, Reason: "dangling_reference",
					Detail: "source memory is not present after ingestion",
				}
				result.Blocked = append(result.Blocked, *loc)
				continue
			}
			ref := &model.DerivedReference{
				ID: input.ID, SourceMemoryID: input.SourceMemoryID, DerivedMemoryID: input.DerivedMemoryID,
				Kind: input.Kind, Path: input.Path, Version: maxInt(input.Version, 1),
				Status: model.RefActive, LockedByTask: input.LockedByTask,
				CreatedAt: now, UpdatedAt: now,
			}
			st.References[ref.ID] = ref
			result.References = append(result.References, ref.ID)
		}

		switch {
		case len(result.Blocked) > 0 && len(result.Accepted) == 0:
			receipt.Status = model.ReceiptBlocked
			receipt.ProcessingStatus = "rejected_by_tombstone"
		case len(result.Blocked) > 0:
			receipt.Status = model.ReceiptPartial
			receipt.ProcessingStatus = "partially_committed"
		case len(result.SkippedStale) > 0:
			receipt.Status = model.ReceiptPartial
			receipt.ProcessingStatus = "stale_entries_skipped"
		default:
			receipt.Status = model.ReceiptSucceeded
			receipt.ProcessingStatus = "committed"
		}
		receipt.MemoryIDs = append([]string(nil), result.Accepted...)
		receipt.Blocks = append([]model.BlockedLocation(nil), result.Blocked...)
		if len(receipt.Blocks) > 0 {
			first := receipt.Blocks[0]
			receipt.BlockedAt = &first
			receipt.Detail = "one or more entries were blocked by deletion tombstones or stale versions"
		}
		st.AddReceipt(receipt)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) resurrectionBlock(st *model.State, input model.MemoryInput, source string, path string) *model.BlockedLocation {
	tomb := st.Tombstones[input.ID]
	if tomb != nil {
		return &model.BlockedLocation{
			Kind: "memory", ID: input.ID, Path: path, Field: "id",
			MemoryID: input.ID, Version: input.Version, Reason: "tombstone_memory_id",
			Detail: fmt.Sprintf("memory %s was deleted at %s by %s", input.ID, tomb.DeletedAt.Format(time.RFC3339), tomb.Operator),
		}
	}
	if input.ID != "" && strings.TrimSpace(input.Content) == "" && input.Kind == "summary" {
		// Expired summaries are resolved by the restore path, not by old imports.
		return nil
	}
	key := input.OriginKey
	if key == "" {
		key = originKey(input.Kind, input.Content)
	}
	if key != "" {
		for _, existing := range st.Tombstones {
			for _, origin := range existing.OriginKeys {
				if origin != key {
					continue
				}
				if source == "manual" {
					continue
				}
				return &model.BlockedLocation{
					Kind: "memory", ID: input.ID, Path: path, Field: "origin_key",
					MemoryID: input.ID, Version: input.Version, Reason: "tombstone_origin_key",
					Detail: fmt.Sprintf("content matches deleted memory %s", existing.MemoryID),
				}
			}
		}
	}
	return nil
}
