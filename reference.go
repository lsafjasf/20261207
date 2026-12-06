package main

import (
	"net/http"
	"strings"
)

type ReferenceSnapshotRequest struct {
	SessionID         string   `json:"sessionId"`
	UserID            string   `json:"userId"`
	ProjectID         string   `json:"projectId"`
	Purpose           string   `json:"purpose"`
	Label             string   `json:"label"`
	MemoryIDs         []string `json:"memoryIds"`
	CandidateIDs      []string `json:"candidateIds"`
	IncludeCandidates bool     `json:"includeCandidates"`
}

type ReferenceResult struct {
	Snapshot   SnapshotRecord `json:"snapshot"`
	APIVersion string         `json:"apiVersion"`
	ItemCount  int            `json:"itemCount"`
}

func (s *Service) CreateReferenceSnapshot(actor Actor, apiVersion string, req ReferenceSnapshotRequest) (ReferenceResult, error) {
	if err := RequirePermission(actor, PermissionSnapshotReference); err != nil {
		return ReferenceResult{}, err
	}
	req.ProjectID = strings.TrimSpace(req.ProjectID)
	req.SessionID = strings.TrimSpace(req.SessionID)
	purpose, err := normalizePurpose(req.Purpose)
	if err != nil && req.SessionID == "" {
		return ReferenceResult{}, err
	}
	owner := strings.TrimSpace(req.UserID)
	if owner == "" {
		owner = actor.UserID
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.store.Data()
	if req.SessionID != "" {
		sessionIndex := findSessionIndex(state, req.SessionID)
		if sessionIndex < 0 {
			return ReferenceResult{}, NewAPIError(http.StatusNotFound, "session_not_found", "session does not exist", map[string]any{"sessionId": req.SessionID})
		}
		session := state.Sessions[sessionIndex]
		owner = session.UserID
		req.ProjectID = session.ProjectID
		purpose = session.Purpose
	}
	if req.ProjectID == "" {
		return ReferenceResult{}, NewAPIError(http.StatusBadRequest, "project_required", "projectId or sessionId is required")
	}
	projectIndex := findProjectIndex(state, req.ProjectID)
	if projectIndex < 0 {
		return ReferenceResult{}, NewAPIError(http.StatusNotFound, "project_not_found", "project does not exist", map[string]any{"projectId": req.ProjectID})
	}
	if state.Projects[projectIndex].Status == StatusProjectDeleted {
		return ReferenceResult{}, deletedProjectFailure(s, actor, "snapshot.reference", req.ProjectID, "snapshot", req.SessionID)
	}
	now := s.Now()
	var items []any

	requestedMemories := len(req.MemoryIDs) > 0
	for _, memoryID := range req.MemoryIDs {
		index := findMemoryIndex(state, memoryID)
		if index < 0 {
			return ReferenceResult{}, NewAPIError(http.StatusNotFound, "memory_not_found", "requested memory does not exist", map[string]any{"memoryId": memoryID})
		}
		memory := state.Memories[index]
		if memory.UserID != owner || memory.ProjectID != req.ProjectID || memory.Purpose != purpose {
			return ReferenceResult{}, NewAPIError(http.StatusConflict, "scope_mismatch", "memory is outside the requested project/purpose isolation scope", map[string]any{"memoryId": memoryID})
		}
		items = append(items, map[string]any{"type": "memory", "memory": MemoryView(memory, actor, now)})
	}

	requestedCandidates := len(req.CandidateIDs) > 0
	for _, candidateID := range req.CandidateIDs {
		index := findCandidateIndex(state, candidateID)
		if index < 0 {
			return ReferenceResult{}, NewAPIError(http.StatusNotFound, "candidate_not_found", "requested candidate does not exist", map[string]any{"candidateId": candidateID})
		}
		candidate := state.Candidates[index]
		if candidate.UserID != owner || candidate.ProjectID != req.ProjectID || candidate.Purpose != purpose {
			return ReferenceResult{}, NewAPIError(http.StatusConflict, "scope_mismatch", "candidate is outside the requested project/purpose isolation scope", map[string]any{"candidateId": candidateID})
		}
		items = append(items, map[string]any{"type": "candidate", "candidate": CandidateView(candidate, actor, now)})
	}

	if !requestedMemories && !requestedCandidates {
		for _, memory := range state.Memories {
			if memory.UserID != owner || memory.ProjectID != req.ProjectID || memory.Purpose != purpose {
				continue
			}
			if memory.Status != StatusMemoryActive || !memory.Validity.ActiveAt(now) {
				continue
			}
			items = append(items, map[string]any{"type": "memory", "memory": MemoryView(memory, actor, now)})
		}
	}
	if req.IncludeCandidates && !requestedCandidates {
		for _, candidate := range state.Candidates {
			if candidate.UserID != owner || candidate.ProjectID != req.ProjectID || candidate.Purpose != purpose {
				continue
			}
			if candidate.Status != StatusCandidatePending || !candidate.Validity.ActiveAt(now) {
				continue
			}
			items = append(items, map[string]any{"type": "candidate", "candidate": CandidateView(candidate, actor, now)})
		}
	}

	scope := map[string]any{"userId": owner, "projectId": req.ProjectID, "purpose": purpose, "sessionId": req.SessionID}
	metadata := map[string]any{"label": strings.TrimSpace(req.Label), "requestedMemoryIds": req.MemoryIDs, "requestedCandidateIds": req.CandidateIDs, "includeCandidates": req.IncludeCandidates}
	record, err := s.writeSnapshotLocked(actor, apiVersion, SnapshotKindReference, scope, items, metadata)
	if err != nil {
		return ReferenceResult{}, NewAPIError(http.StatusInternalServerError, "snapshot_write_failed", err.Error())
	}
	s.recordAuditLocked(actor, "snapshot.reference", "snapshot", record.ID, StatusCandidateMerged, map[string]any{"projectId": req.ProjectID, "purpose": purpose, "itemCount": len(items)})
	if err := s.store.Persist(); err != nil {
		return ReferenceResult{}, err
	}
	return ReferenceResult{Snapshot: record, APIVersion: apiVersion, ItemCount: len(items)}, nil
}
