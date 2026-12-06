package service

import (
	"fmt"
	"time"

	"memoryd/internal/mock"
	"memoryd/internal/model"
)

func (s *Service) PreviewRestore(req model.RestoreRequest) (*model.RestorePlan, *model.Receipt, error) {
	if req.Operator == "" {
		return nil, nil, errValidation("operator is required")
	}
	if req.BackupID == "" {
		return nil, nil, errValidation("backup_id is required")
	}
	var plan *model.RestorePlan
	var receipt *model.Receipt
	err := s.store.Update(func(st *model.State) error {
		backup := st.Backups[req.BackupID]
		if backup == nil {
			return errNotFound("backup %s", req.BackupID)
		}
		version := st.AdvanceVersion()
		now := s.clock()
		plan = s.buildRestorePlan(st, backup, req, version, now)
		receipt = s.startReceipt(st, version, "restore_preview", req.Operator, model.PurgeScope{})
		receipt.BackupID = backup.ID
		if plan.BlockedAt != nil {
			receipt.Status = model.ReceiptPartial
			receipt.ProcessingStatus = "planned_with_blocks"
			receipt.BlockedAt = plan.BlockedAt
			receipt.Blocks = planBlocks(plan)
			receipt.Detail = fmt.Sprintf("plan %s blocked %d backup entries", plan.ID, len(plan.Diff.BlockedByTombstone))
		} else {
			receipt.Status = model.ReceiptSucceeded
			receipt.ProcessingStatus = "planned"
			receipt.Detail = fmt.Sprintf("plan %s produced", plan.ID)
		}
		st.Plans[plan.ID] = plan
		st.AddReceipt(receipt)
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return plan, receipt, nil
}

func (s *Service) buildRestorePlan(st *model.State, backup *model.Backup, req model.RestoreRequest, version int64, now time.Time) *model.RestorePlan {
	plan := &model.RestorePlan{
		ID: fmt.Sprintf("plan-%06d", version), Version: version, BackupID: backup.ID,
		Operator: req.Operator, Allow: req.Allow, ConfirmedTasks: req.ConfirmedTasks,
		CreatedAt: now,
	}
	plan.Diff = model.DifferenceScope{
		BackupID: backup.ID, BackupVersion: backup.Version,
		MemoryIDs:  append([]string(nil), req.Allow.MemoryIDs...),
		Kinds:      append([]string(nil), req.Allow.Kinds...),
		SessionIDs: append([]string(nil), req.Allow.SessionIDs...),
		PackageIDs: append([]string(nil), req.Allow.PackageIDs...),
	}
	outcomes := map[string]string{}

	for i, memory := range backup.Memories {
		path := fmt.Sprintf("backup.memories[%d]", i)
		item := model.RestoreItem{Kind: "memory", ID: memory.ID, Path: path, MemoryID: memory.ID}
		if loc := s.backupTombstoneBlock(st, backup, memory, path); loc != nil {
			item.Action = "blocked"
			item.Reason = loc.Reason
			item.BlockedAt = loc
			plan.Items = append(plan.Items, item)
			plan.Diff.BlockedByTombstone = append(plan.Diff.BlockedByTombstone, memory.ID)
			outcomes[memory.ID] = "blocked"
			if plan.BlockedAt == nil {
				plan.BlockedAt = loc
			}
			continue
		}
		if !allowedMemory(memory, req.Allow) {
			item.Action = "excluded"
			item.Reason = "outside_restore_allow_scope"
			plan.Items = append(plan.Items, item)
			plan.Diff.ExcludedByScope = append(plan.Diff.ExcludedByScope, memory.ID)
			outcomes[memory.ID] = "excluded"
			continue
		}

		if mock.SummaryIsExpired(memory, now) {
			expired := s.mock.ExpiredSummary(memory.ID, maxInt(memory.Version, 1), now)
			plan.Expired = append(plan.Expired, expired)
			item.Action = "restore_expired_summary"
			item.Source = expired.Source
			item.Reason = "backup_summary_expired; content obtained from local mock"
			plan.Diff.ExpiredSummaries = append(plan.Diff.ExpiredSummaries, memory.ID)
			outcomes[memory.ID] = "restorable"
			st.MockSummaries[expired.ID] = &expired
			plan.Items = append(plan.Items, item)
			continue
		}
		existing := st.Memories[memory.ID]
		switch {
		case existing == nil:
			item.Action = "add"
			plan.Diff.Added = append(plan.Diff.Added, memory.ID)
		case existing.Status == model.MemoryActive && existing.Version == memory.Version &&
			existing.Content == memory.Content:
			item.Action = "unchanged"
			plan.Diff.Unchanged = append(plan.Diff.Unchanged, memory.ID)
		case existing.Version > memory.Version:
			item.Action = "unchanged"
			item.Reason = "existing_memory_has_newer_version"
			plan.Diff.Unchanged = append(plan.Diff.Unchanged, memory.ID)
		default:
			item.Action = "update"
			plan.Diff.Updated = append(plan.Diff.Updated, memory.ID)
		}
		plan.Items = append(plan.Items, item)
		outcomes[memory.ID] = "restorable"
	}

	for i, ref := range backup.References {
		path := fmt.Sprintf("backup.references[%d]", i)
		item := model.RestoreItem{Kind: "reference", ID: ref.ID, Path: path, MemoryID: ref.SourceMemoryID}
		loc := referenceTombstoneBlock(st, ref, path, backup.ID)
		if loc != nil {
			item.Action = "blocked"
			item.Reason = loc.Reason
			item.BlockedAt = loc
			plan.Items = append(plan.Items, item)
			plan.Diff.BlockedByTombstone = append(plan.Diff.BlockedByTombstone, ref.ID)
			if plan.BlockedAt == nil {
				plan.BlockedAt = loc
			}
			continue
		}
		if outcome := outcomes[ref.SourceMemoryID]; outcome == "blocked" || outcome == "excluded" {
			item.Action = "excluded"
			item.Reason = "source_memory_" + outcome
			plan.Items = append(plan.Items, item)
			plan.Diff.ExcludedByScope = append(plan.Diff.ExcludedByScope, ref.ID)
			continue
		}
		if outcome := outcomes[ref.DerivedMemoryID]; outcome == "blocked" || outcome == "excluded" {
			item.Action = "excluded"
			item.Reason = "derived_memory_" + outcome
			plan.Items = append(plan.Items, item)
			plan.Diff.ExcludedByScope = append(plan.Diff.ExcludedByScope, ref.ID)
			continue
		}
		if outcomes[ref.SourceMemoryID] == "" && st.Memories[ref.SourceMemoryID] == nil {
			item.Action = "excluded"
			item.Reason = "dangling_reference"
			plan.Items = append(plan.Items, item)
			plan.Diff.ExcludedByScope = append(plan.Diff.ExcludedByScope, ref.ID)
			continue
		}
		if ref.DerivedMemoryID != "" && outcomes[ref.DerivedMemoryID] == "" && st.Memories[ref.DerivedMemoryID] == nil {
			item.Action = "excluded"
			item.Reason = "dangling_reference"
			plan.Items = append(plan.Items, item)
			plan.Diff.ExcludedByScope = append(plan.Diff.ExcludedByScope, ref.ID)
			continue
		}
		if !allowedReference(ref, req.Allow) {
			item.Action = "excluded"
			item.Reason = "outside_restore_allow_scope"
			plan.Items = append(plan.Items, item)
			plan.Diff.ExcludedByScope = append(plan.Diff.ExcludedByScope, ref.ID)
			continue
		}
		if st.References[ref.ID] != nil {
			item.Action = "unchanged"
		} else {
			item.Action = "add"
			plan.Diff.Added = append(plan.Diff.Added, ref.ID)
		}
		plan.Items = append(plan.Items, item)
	}

	for i, task := range backup.Tasks {
		path := fmt.Sprintf("backup.tasks[%d]", i)
		item := model.RestoreItem{Kind: "task", ID: task.ID, Path: path}
		if !allowedTask(task, req.Allow) {
			item.Action = "excluded"
			item.Reason = "outside_restore_allow_scope"
			plan.Items = append(plan.Items, item)
			plan.Diff.ExcludedByScope = append(plan.Diff.ExcludedByScope, task.ID)
			continue
		}
		if task.Status == model.TaskRunning {
			if contains(req.ConfirmedTasks, task.ID) {
				item.Action = "confirmed_running"
				item.Reason = "operator reconfirmed the running task before restore"
			} else {
				item.Action = "awaiting_reconfirmation"
				item.Reason = "task was running at backup time and must be reconfirmed"
				plan.Diff.TasksNeedingReconfirmation = append(plan.Diff.TasksNeedingReconfirmation, task.ID)
			}
		} else {
			item.Action = "restore"
		}
		plan.Items = append(plan.Items, item)
	}

	return plan
}

func (s *Service) backupTombstoneBlock(st *model.State, backup *model.Backup, memory model.Memory, path string) *model.BlockedLocation {
	tomb := st.Tombstones[memory.ID]
	if tomb != nil {
		return &model.BlockedLocation{
			Kind: "backup", ID: backup.ID, Path: path, Field: "id", MemoryID: memory.ID,
			BackupID: backup.ID, Version: backup.Version, Reason: "tombstone_memory_id",
			Detail: fmt.Sprintf("backup entry %s is blocked by tombstone %s", memory.ID, tomb.ID),
		}
	}
	key := memory.OriginKey
	if key == "" {
		key = originKey(memory.Kind, memory.Content)
	}
	for _, candidate := range st.Tombstones {
		for _, origin := range candidate.OriginKeys {
			if origin != key {
				continue
			}
			if backup.CapturedAt.After(candidate.DeletedAt) {
				continue
			}
			return &model.BlockedLocation{
				Kind: "backup", ID: backup.ID, Path: path, Field: "origin_key", MemoryID: memory.ID,
				BackupID: backup.ID, Version: backup.Version, Reason: "tombstone_origin_key",
				Detail: fmt.Sprintf("old backup content matches deleted memory %s", candidate.MemoryID),
			}
		}
	}
	return nil
}

func referenceTombstoneBlock(st *model.State, ref model.DerivedReference, path, backupID string) *model.BlockedLocation {
	for _, memoryID := range []string{ref.SourceMemoryID, ref.DerivedMemoryID} {
		if memoryID == "" {
			continue
		}
		if tomb := st.Tombstones[memoryID]; tomb != nil {
			return &model.BlockedLocation{
				Kind: "backup", ID: backupID, Path: path, Field: "source_memory_id",
				MemoryID: memoryID, ReferenceID: ref.ID, BackupID: backupID,
				Reason: "tombstone_derived_reference",
				Detail: fmt.Sprintf("reference %s points at tombstoned memory %s", ref.ID, memoryID),
			}
		}
	}
	if ref.LockedByTask != "" {
		if task := st.Tasks[ref.LockedByTask]; task != nil && task.Status == model.TaskAwaiting {
			return &model.BlockedLocation{
				Kind: "backup", ID: backupID, Path: path, ReferenceID: ref.ID,
				MemoryID: ref.SourceMemoryID, TaskID: ref.LockedByTask, BackupID: backupID,
				Reason: "task_reconfirmation_required",
				Detail: "reference lease belongs to a task that has not been reconfirmed",
			}
		}
	}
	return nil
}

func allowedMemory(memory model.Memory, allow model.RestoreAllow) bool {
	if len(allow.MemoryIDs) > 0 && contains(allow.MemoryIDs, memory.ID) {
		return true
	}
	filtered := len(allow.MemoryIDs) > 0 || len(allow.Kinds) > 0 || len(allow.SessionIDs) > 0 || len(allow.PackageIDs) > 0
	if !filtered {
		return true
	}
	if len(memory.DerivedFrom) > 0 && !allow.IncludeDerived {
		return false
	}
	if len(allow.MemoryIDs) > 0 && !contains(allow.MemoryIDs, memory.ID) {
		return false
	}
	if len(allow.Kinds) > 0 && !contains(allow.Kinds, memory.Kind) {
		return false
	}
	if len(allow.SessionIDs) > 0 && !contains(allow.SessionIDs, memory.SessionID) {
		return false
	}
	if len(allow.PackageIDs) > 0 && !contains(allow.PackageIDs, memory.PackageID) {
		return false
	}
	return true
}

func allowedReference(ref model.DerivedReference, allow model.RestoreAllow) bool {
	if len(allow.MemoryIDs) > 0 &&
		!contains(allow.MemoryIDs, ref.SourceMemoryID) &&
		!contains(allow.MemoryIDs, ref.DerivedMemoryID) {
		return false
	}
	return true
}

func allowedTask(task model.Task, allow model.RestoreAllow) bool {
	if len(allow.TaskIDs) > 0 && !contains(allow.TaskIDs, task.ID) {
		return false
	}
	if len(allow.SessionIDs) > 0 && !contains(allow.SessionIDs, task.SessionID) {
		return false
	}
	return true
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func planBlocks(plan *model.RestorePlan) []model.BlockedLocation {
	blocks := []model.BlockedLocation{}
	for _, item := range plan.Items {
		if item.BlockedAt != nil {
			blocks = append(blocks, *item.BlockedAt)
		}
	}
	return blocks
}
