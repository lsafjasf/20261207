package main

import (
	"strings"
	"time"
)

type CreateCandidateRequest struct {
	ID         string     `json:"id"`
	UserID     string     `json:"userId"`
	ProjectID  string     `json:"projectId"`
	Purpose    string     `json:"purpose"`
	Key        string     `json:"key"`
	Value      string     `json:"value"`
	Title      string     `json:"title"`
	ValidFrom  *time.Time `json:"validFrom,omitempty"`
	ValidUntil *time.Time `json:"validUntil,omitempty"`
	Source     *Source    `json:"source,omitempty"`
	Confidence float64    `json:"confidence"`
}

func (s *Service) CreateCandidate(actor Actor, req CreateCandidateRequest) (Candidate, error) {
	if err := RequirePermission(actor, PermissionCandidateWrite); err != nil {
		return Candidate{}, err
	}
	req.ProjectID = strings.TrimSpace(req.ProjectID)
	req.Key = strings.TrimSpace(req.Key)
	req.Value = strings.TrimSpace(req.Value)
	purpose, err := normalizePurpose(req.Purpose)
	if err != nil {
		return Candidate{}, err
	}
	if req.ProjectID == "" {
		return Candidate{}, NewAPIError(400, "project_required", "projectId is required")
	}
	if req.Key == "" {
		return Candidate{}, NewAPIError(400, "key_required", "preference key is required")
	}
	if req.Value == "" {
		return Candidate{}, NewAPIError(400, "value_required", "preference value is required")
	}
	owner := strings.TrimSpace(req.UserID)
	if owner == "" {
		owner = actor.UserID
	}
	now := s.Now()
	validity := TimeRange{ValidFrom: now}
	if req.ValidFrom != nil {
		validity.ValidFrom = req.ValidFrom.UTC()
	}
	if req.ValidUntil != nil {
		validity.ValidUntil = timePointer(req.ValidUntil.UTC())
	}
	if validity.ValidUntil != nil && validity.ValidUntil.Before(validity.ValidFrom) {
		return Candidate{}, NewAPIError(400, "invalid_validity", "validUntil must not be before validFrom")
	}
	source := Source{Kind: "manual", Label: "人工创建记忆候选", Version: "manual-1"}
	if req.Source != nil {
		source = *req.Source
		if strings.TrimSpace(source.Kind) == "" {
			source.Kind = "manual"
		}
		if strings.TrimSpace(source.Label) == "" {
			source.Label = "人工创建记忆候选"
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.store.Data()
	projectIndex := findProjectIndex(state, req.ProjectID)
	if projectIndex < 0 {
		s.recordFailureLocked(actor, "candidate.create", "project_not_found", "cannot create candidate in unknown project", 404, map[string]any{"projectId": req.ProjectID, "resourceType": "candidate"})
		_ = s.store.Persist()
		return Candidate{}, NewAPIError(404, "project_not_found", "project does not exist", map[string]any{"projectId": req.ProjectID})
	}
	if state.Projects[projectIndex].Status == StatusProjectDeleted {
		s.recordFailureLocked(actor, "candidate.create", ReasonProjectDeleted, "cannot create candidate in deleted project", 409, map[string]any{"projectId": req.ProjectID, "resourceType": "candidate"})
		_ = s.store.Persist()
		return Candidate{}, NewAPIError(409, ReasonProjectDeleted, "project is deleted; candidates are isolated and invalidated", map[string]any{"projectId": req.ProjectID})
	}
	id := strings.TrimSpace(req.ID)
	if id != "" {
		if err := validateID(id, "candidate id"); err != nil {
			return Candidate{}, err
		}
		if findCandidateIndex(state, id) >= 0 {
			return Candidate{}, NewAPIError(409, "candidate_exists", "candidate id already exists", map[string]any{"candidateId": id})
		}
	} else {
		id = s.store.NextID("cand")
	}
	candidate := Candidate{
		ID: id, UserID: owner, ProjectID: req.ProjectID, Purpose: purpose,
		Key: req.Key, Value: req.Value, Title: strings.TrimSpace(req.Title),
		Status: StatusCandidatePending, Validity: validity, Source: source,
		Confidence: req.Confidence, CreatedAt: now, UpdatedAt: now,
	}
	state.Candidates = append(state.Candidates, candidate)
	s.recordAuditLocked(actor, "candidate.create", "candidate", id, StatusCandidatePending, map[string]any{"projectId": req.ProjectID, "purpose": purpose, "key": req.Key})
	if err := s.store.Persist(); err != nil {
		return Candidate{}, err
	}
	return candidate, nil
}
