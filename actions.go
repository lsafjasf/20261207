package main

import (
	"net/http"
	"strings"
)

type DecisionRequest struct {
	Reason string `json:"reason"`
}

func deletedProjectFailure(s *Service, actor Actor, operation, projectID, resourceType, resourceID string) error {
	s.recordFailureLocked(actor, operation, ReasonProjectDeleted, "operation rejected because project was deleted", http.StatusConflict, map[string]any{
		"projectId": projectID, "resourceType": resourceType, "resourceId": resourceID,
	})
	_ = s.store.Persist()
	return NewAPIError(http.StatusConflict, ReasonProjectDeleted, "project is deleted; corresponding preferences are invalid", map[string]any{"projectId": projectID})
}

func (s *Service) MergeCandidate(actor Actor, apiVersion, candidateID string, req DecisionRequest) (ActionResult, error) {
	if err := RequirePermission(actor, PermissionCandidateMerge); err != nil {
		return ActionResult{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.store.Data()
	index := findCandidateIndex(state, candidateID)
	if index < 0 {
		return ActionResult{}, NewAPIError(http.StatusNotFound, "candidate_not_found", "memory candidate does not exist", map[string]any{"candidateId": candidateID})
	}
	candidate := state.Candidates[index]
	projectIndex := findProjectIndex(state, candidate.ProjectID)
	if projectIndex >= 0 && state.Projects[projectIndex].Status == StatusProjectDeleted || candidate.InvalidReason == ReasonProjectDeleted || candidate.InvalidReason == ReasonOriginProjectDeleted {
		return ActionResult{}, deletedProjectFailure(s, actor, "candidate.merge", candidate.ProjectID, "candidate", candidate.ID)
	}
	if candidate.Status != StatusCandidatePending {
		return ActionResult{}, NewAPIError(http.StatusConflict, "candidate_not_pending", "only pending candidates can be merged", map[string]any{"candidateId": candidate.ID, "status": candidate.Status})
	}
	now := s.Now()
	if !candidate.Validity.ActiveAt(now) {
		s.recordFailureLocked(actor, "candidate.merge", ReasonCandidateExpired, "expired candidate cannot be merged", http.StatusConflict, map[string]any{"projectId": candidate.ProjectID, "resourceType": "candidate", "resourceId": candidate.ID})
		_ = s.store.Persist()
		return ActionResult{}, NewAPIError(http.StatusConflict, ReasonCandidateExpired, "candidate is outside its validity period", map[string]any{"candidateId": candidate.ID})
	}

	var superseded []Memory
	nextVersion := 1
	for memoryIndex := range state.Memories {
		memory := &state.Memories[memoryIndex]
		if memory.UserID != candidate.UserID || memory.ProjectID != candidate.ProjectID || memory.Purpose != candidate.Purpose || memory.Key != candidate.Key {
			continue
		}
		if memory.Status == StatusMemoryActive {
			memory.Status = StatusMemorySuperseded
			memory.SupersededByMemoryID = "pending-new-memory"
			memory.UpdatedAt = now
			superseded = append(superseded, *memory)
			if memory.Version+1 > nextVersion {
				nextVersion = memory.Version + 1
			}
		}
	}

	memoryID := s.store.NextID("mem")
	for i := range state.Memories {
		if state.Memories[i].SupersededByMemoryID == "pending-new-memory" {
			state.Memories[i].SupersededByMemoryID = memoryID
		}
	}
	memory := Memory{
		ID: memoryID, UserID: candidate.UserID, ProjectID: candidate.ProjectID,
		Purpose: candidate.Purpose, Key: candidate.Key, Value: candidate.Value,
		Status: StatusMemoryActive, Version: nextVersion, Validity: candidate.Validity,
		Source: candidate.Source, CandidateID: candidate.ID,
		CreatedAt: now, UpdatedAt: now,
	}
	state.Memories = append(state.Memories, memory)

	decidedAt := now
	candidate.Status = StatusCandidateMerged
	candidate.DecidedAt = &decidedAt
	candidate.DecisionActorID = actor.UserID
	candidate.MergedMemoryID = memoryID
	candidate.UpdatedAt = now
	state.Candidates[index] = candidate

	items := []any{
		map[string]any{"candidate": CandidateView(candidate, actor, now)},
		map[string]any{"memory": MemoryView(memory, actor, now)},
	}
	if len(superseded) > 0 {
		views := make([]map[string]any, 0, len(superseded))
		for _, old := range superseded {
			old.SupersededByMemoryID = memoryID
			views = append(views, MemoryView(old, actor, now))
		}
		items = append(items, map[string]any{"supersededMemories": views})
	}
	scope := map[string]any{"userId": candidate.UserID, "projectId": candidate.ProjectID, "purpose": candidate.Purpose, "key": candidate.Key}
	metadata := map[string]any{"decision": "merge", "candidateId": candidate.ID, "memoryId": memoryID, "supersededCount": len(superseded)}
	snapshot, err := s.writeSnapshotLocked(actor, apiVersion, SnapshotKindMerge, scope, items, metadata)
	if err != nil {
		return ActionResult{}, NewAPIError(http.StatusInternalServerError, "snapshot_write_failed", err.Error())
	}
	s.recordAuditLocked(actor, "candidate.merge", "candidate", candidate.ID, StatusCandidateMerged, map[string]any{
		"memoryId": memoryID, "snapshotId": snapshot.ID, "projectId": candidate.ProjectID, "purpose": candidate.Purpose,
	})
	if err := s.store.Persist(); err != nil {
		return ActionResult{}, err
	}
	return ActionResult{Candidate: candidate, Memory: &memory, Snapshot: snapshot, APIVersion: apiVersion}, nil
}

func (s *Service) RejectCandidate(actor Actor, apiVersion, candidateID string, req DecisionRequest) (ActionResult, error) {
	if err := RequirePermission(actor, PermissionCandidateReject); err != nil {
		return ActionResult{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.store.Data()
	index := findCandidateIndex(state, candidateID)
	if index < 0 {
		return ActionResult{}, NewAPIError(http.StatusNotFound, "candidate_not_found", "memory candidate does not exist", map[string]any{"candidateId": candidateID})
	}
	candidate := state.Candidates[index]
	projectIndex := findProjectIndex(state, candidate.ProjectID)
	if (projectIndex >= 0 && state.Projects[projectIndex].Status == StatusProjectDeleted) || candidate.InvalidReason == ReasonProjectDeleted || candidate.InvalidReason == ReasonOriginProjectDeleted {
		return ActionResult{}, deletedProjectFailure(s, actor, "candidate.reject", candidate.ProjectID, "candidate", candidate.ID)
	}
	if candidate.Status != StatusCandidatePending {
		return ActionResult{}, NewAPIError(http.StatusConflict, "candidate_not_pending", "only pending candidates can be rejected", map[string]any{"candidateId": candidate.ID, "status": candidate.Status})
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = "人工拒绝该记忆候选"
	}
	now := s.Now()
	decidedAt := now
	candidate.Status = StatusCandidateRejected
	candidate.RejectionReason = reason
	candidate.DecidedAt = &decidedAt
	candidate.DecisionActorID = actor.UserID
	candidate.UpdatedAt = now
	state.Candidates[index] = candidate

	items := []any{map[string]any{"candidate": CandidateView(candidate, actor, now), "decision": "rejected", "reason": reason}}
	scope := map[string]any{"userId": candidate.UserID, "projectId": candidate.ProjectID, "purpose": candidate.Purpose, "key": candidate.Key}
	metadata := map[string]any{"decision": "reject", "candidateId": candidate.ID, "reason": reason}
	snapshot, err := s.writeSnapshotLocked(actor, apiVersion, SnapshotKindReject, scope, items, metadata)
	if err != nil {
		return ActionResult{}, NewAPIError(http.StatusInternalServerError, "snapshot_write_failed", err.Error())
	}
	s.recordAuditLocked(actor, "candidate.reject", "candidate", candidate.ID, StatusCandidateRejected, map[string]any{
		"snapshotId": snapshot.ID, "projectId": candidate.ProjectID, "purpose": candidate.Purpose, "reason": reason,
	})
	if err := s.store.Persist(); err != nil {
		return ActionResult{}, err
	}
	return ActionResult{Candidate: candidate, Snapshot: snapshot, APIVersion: apiVersion}, nil
}
