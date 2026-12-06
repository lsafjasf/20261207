package main

import (
	"net/http"
	"strings"
)

type DeleteProjectRequest struct {
	Reason string `json:"reason"`
}

type DeleteProjectResult struct {
	Project               Project         `json:"project"`
	InvalidatedCandidates int             `json:"invalidatedCandidates"`
	InvalidatedMemories   int             `json:"invalidatedMemories"`
	RevokedAuthorizations int             `json:"revokedAuthorizations"`
	ClosedSessions        int             `json:"closedSessions"`
	Failures              []FailureRecord `json:"failures"`
}

func (s *Service) DeleteProject(actor Actor, projectID string, req DeleteProjectRequest) (DeleteProjectResult, error) {
	if err := RequirePermission(actor, PermissionProjectDelete); err != nil {
		return DeleteProjectResult{}, err
	}
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return DeleteProjectResult{}, NewAPIError(http.StatusBadRequest, "project_required", "project id is required")
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = ReasonProjectDeleted
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.store.Data()
	projectIndex := findProjectIndex(state, projectID)
	if projectIndex < 0 {
		return DeleteProjectResult{}, NewAPIError(http.StatusNotFound, "project_not_found", "project does not exist", map[string]any{"projectId": projectID})
	}
	if state.Projects[projectIndex].Status == StatusProjectDeleted {
		s.recordFailureLocked(actor, "project.delete", ReasonProjectDeleted, "project deletion requested for an already deleted project", http.StatusConflict, map[string]any{"projectId": projectID, "resourceType": "project", "resourceId": projectID})
		_ = s.store.Persist()
		return DeleteProjectResult{}, NewAPIError(http.StatusConflict, ReasonProjectDeleted, "project is already deleted", map[string]any{"projectId": projectID})
	}
	now := s.Now()
	deletedAt := now
	project := state.Projects[projectIndex]
	project.Status = StatusProjectDeleted
	project.DeletedAt = &deletedAt
	project.DeleteReason = reason
	state.Projects[projectIndex] = project

	result := DeleteProjectResult{Project: project, Failures: []FailureRecord{}}
	for candidateIndex := range state.Candidates {
		candidate := state.Candidates[candidateIndex]
		if candidate.ProjectID != projectID || candidate.Status == StatusCandidateInvalid {
			continue
		}
		previous := candidate.Status
		candidate.PreviousStatus = previous
		candidate.Status = StatusCandidateInvalid
		candidate.InvalidatedAt = &now
		candidate.InvalidReason = ReasonProjectDeleted
		candidate.UpdatedAt = now
		state.Candidates[candidateIndex] = candidate
		record := s.recordFailureLocked(actor, "project.delete", ReasonProjectDeleted,
			"memory candidate invalidated synchronously after project deletion", http.StatusGone,
			map[string]any{"projectId": projectID, "resourceType": "candidate", "resourceId": candidate.ID, "previousStatus": previous})
		result.Failures = append(result.Failures, record)
		result.InvalidatedCandidates++
	}
	for memoryIndex := range state.Memories {
		memory := state.Memories[memoryIndex]
		belongsToProject := memory.ProjectID == projectID || memory.OriginProjectID == projectID
		if !belongsToProject || memory.Status == StatusMemoryInvalid {
			continue
		}
		if memory.Status == StatusMemoryActive {
			memory.Status = StatusMemoryInvalid
		}
		memory.InvalidatedAt = &now
		if memory.OriginProjectID == projectID && memory.ProjectID != projectID {
			memory.InvalidReason = ReasonOriginProjectDeleted
		} else {
			memory.InvalidReason = ReasonProjectDeleted
		}
		memory.UpdatedAt = now
		state.Memories[memoryIndex] = memory
		if memory.Status == StatusMemoryInvalid {
			record := s.recordFailureLocked(actor, "project.delete", memory.InvalidReason,
				"preference memory invalidated synchronously after project deletion", http.StatusGone,
				map[string]any{"projectId": projectID, "resourceType": "memory", "resourceId": memory.ID, "targetProjectId": memory.ProjectID})
			result.Failures = append(result.Failures, record)
			result.InvalidatedMemories++
		}
	}
	for authIndex := range state.Authorizations {
		auth := state.Authorizations[authIndex]
		if auth.Status != StatusAuthorizationActive || (auth.SourceProjectID != projectID && auth.TargetProjectID != projectID) {
			continue
		}
		auth.Status = StatusAuthorizationRevoked
		auth.RevokedAt = &now
		auth.RevokeReason = ReasonProjectDeleted
		state.Authorizations[authIndex] = auth
		result.RevokedAuthorizations++
	}
	for sessionIndex := range state.Sessions {
		session := state.Sessions[sessionIndex]
		if session.ProjectID != projectID || session.Status != StatusSessionActive {
			continue
		}
		session.Status = StatusSessionClosed
		session.UpdatedAt = now
		state.Sessions[sessionIndex] = session
		result.ClosedSessions++
	}
	s.recordAuditLocked(actor, "project.delete", "project", projectID, StatusProjectDeleted, map[string]any{
		"invalidatedCandidates": result.InvalidatedCandidates,
		"invalidatedMemories":   result.InvalidatedMemories,
		"revokedAuthorizations": result.RevokedAuthorizations,
		"closedSessions":        result.ClosedSessions,
	})
	if err := s.store.Persist(); err != nil {
		return DeleteProjectResult{}, err
	}
	return result, nil
}
