package memoryexport

import (
	"encoding/json"
	"fmt"
)

type ResolveConflictRequest struct {
	TenantID string `json:"tenant_id"`
	ActorID  string `json:"actor_id"`
	Role     Role   `json:"role"`
	Decision string `json:"decision"`
}

const (
	DecisionKeepCurrent    = "keep_current"
	DecisionAcceptIncoming = "accept_incoming"
)

type ConflictResolution struct {
	Conflict *Conflict  `json:"conflict"`
	Job      *ImportJob `json:"job"`
}

func (s *Service) ListConflicts(importID string) ([]*Conflict, error) {
	if _, ok := s.store.GetJob(importID); !ok {
		return nil, apiError("import_not_found", "import job not found", 404)
	}
	conflicts := s.store.ListConflicts(importID)
	if len(conflicts) == 0 {
		return []*Conflict{}, nil
	}
	return conflicts, nil
}

func (s *Service) ResolveConflict(importID, conflictID string, request ResolveConflictRequest) (*ConflictResolution, error) {
	if err := validateIdentity(request.TenantID, request.ActorID, request.Role); err != nil {
		return nil, err
	}
	if !canImport(request.Role) {
		return nil, apiError("review_forbidden", "only owner and admin roles may resolve conflicts", 403)
	}
	job, ok := s.store.GetJob(importID)
	if !ok {
		return nil, apiError("import_not_found", "import job not found", 404)
	}
	if job.TenantID != request.TenantID {
		return nil, apiError("tenant_mismatch", "conflict tenant does not match request tenant", 403)
	}
	conflict, ok := s.store.GetConflict(conflictID)
	if !ok || conflict.ImportID != importID {
		return nil, apiError("conflict_not_found", "import conflict not found", 404)
	}
	if conflict.TenantID != request.TenantID {
		return nil, apiError("tenant_mismatch", "conflict tenant does not match request tenant", 403)
	}
	if conflict.Status != "pending_review" || conflict.ResolutionStatus != "unresolved" {
		return nil, apiError("conflict_already_resolved", "conflict has already been resolved", 409)
	}

	now := s.now().UTC()
	conflict.ResolvedBy = request.ActorID
	conflict.ResolvedAt = &now
	conflict.Status = "resolved"

	switch request.Decision {
	case DecisionKeepCurrent:
		conflict.ProcessingStatus = "kept_current"
		conflict.ResolutionStatus = "kept_current"
		conflict.Resolution = "current record retained"
	case DecisionAcceptIncoming:
		if err := s.applyConflictIncoming(job, conflict); err != nil {
			conflict.ProcessingStatus = "rejected"
			conflict.ResolutionStatus = errorCode(err, "incoming_rejected")
			conflict.Resolution = err.Error()
		} else {
			conflict.ProcessingStatus = "applied"
			conflict.ResolutionStatus = "accepted_incoming"
			conflict.Resolution = "incoming record accepted"
			job.Counts.Restored++
		}
	default:
		return nil, apiError("decision_invalid", "decision must be keep_current or accept_incoming", 400)
	}

	updated := s.store.UpdateConflict(conflict)
	s.refreshJobConflicts(job)
	updatedJob := s.store.UpdateJob(job)
	return &ConflictResolution{Conflict: updated, Job: updatedJob}, nil
}

func (s *Service) applyConflictIncoming(job *ImportJob, conflict *Conflict) error {
	switch conflict.EntityType {
	case "memory":
		var parsed MemoryExport
		if err := json.Unmarshal(conflict.Incoming.Payload, &parsed); err != nil {
			return s.rejectConflict(job, conflict, "incoming_payload_invalid", "incoming memory payload is invalid")
		}
		record := sanitizedMemoryExport(parsed)
		if record.TenantID != job.TenantID || record.Purpose != job.Purpose {
			return s.rejectConflict(job, conflict, "purpose_not_allowed", "incoming memory is outside the approved tenant or purpose")
		}
		if !containsScope(job.MemoryScopes, record.Scope) {
			return s.rejectConflict(job, conflict, "memory_scope_not_allowed", "incoming memory is outside the approved import scope")
		}
		if deleted, tombstone := s.store.IsTombstoned(job.TenantID, record.ID); deleted {
			return s.rejectConflict(job, conflict, "tombstone_wins",
				fmt.Sprintf("deletion tombstone version %d remains effective", tombstone.Version))
		}
		memory := Memory{
			ID:        record.ID,
			TenantID:  record.TenantID,
			OwnerID:   record.OwnerID,
			Scope:     record.Scope,
			Kind:      record.Kind,
			Title:     record.Title,
			Content:   record.Content,
			Purposes:  []string{job.Purpose},
			Version:   record.Version,
			UpdatedAt: record.UpdatedAt,
		}
		if _, err := s.store.AddMemory(memory); err != nil {
			return s.rejectConflict(job, conflict, "memory_invalid", err.Error())
		}
	case "validation_run":
		var parsed ValidationRunExport
		if err := json.Unmarshal(conflict.Incoming.Payload, &parsed); err != nil {
			return s.rejectConflict(job, conflict, "incoming_payload_invalid", "incoming validation payload is invalid")
		}
		record := sanitizedValidationExport(parsed)
		if record.TenantID != job.TenantID || record.Purpose != job.Purpose {
			return s.rejectConflict(job, conflict, "purpose_not_allowed", "incoming validation is outside the approved tenant or purpose")
		}
		if !containsScope(job.MemoryScopes, record.Scope) {
			return s.rejectConflict(job, conflict, "memory_scope_not_allowed", "incoming validation is outside the approved import scope")
		}
		run := ValidationRun{
			ID:              record.ID,
			TenantID:        record.TenantID,
			OwnerID:         record.OwnerID,
			Scope:           record.Scope,
			Check:           record.Check,
			Status:          record.Status,
			ExecutionResult: redactMap(record.ExecutionResult),
			Purposes:        []string{job.Purpose},
			Version:         record.Version,
			ExecutedAt:      record.ExecutedAt,
		}
		if _, err := s.store.AddValidationRun(run); err != nil {
			return s.rejectConflict(job, conflict, "validation_invalid", err.Error())
		}
	case "authorization":
		var record AuthorizationGrant
		if err := json.Unmarshal(conflict.Incoming.Payload, &record); err != nil {
			return s.rejectConflict(job, conflict, "incoming_payload_invalid", "incoming authorization payload is invalid")
		}
		if record.TenantID != job.TenantID || !containsPurpose(record.Purposes, job.Purpose) {
			return s.rejectConflict(job, conflict, "purpose_not_allowed", "incoming authorization is outside the approved tenant or purpose")
		}
		if !allScopesAllowed(job.MemoryScopes, record.MemoryScopes) {
			return s.rejectConflict(job, conflict, "memory_scope_not_allowed", "incoming authorization grants a scope outside the approved import scope")
		}
		if _, err := s.store.AddAuthorizationGrant(record); err != nil {
			return s.rejectConflict(job, conflict, "authorization_invalid", err.Error())
		}
	default:
		return s.rejectConflict(job, conflict, "entity_type_unsupported", "incoming entity type is unsupported")
	}
	return nil
}

func (s *Service) rejectConflict(job *ImportJob, conflict *Conflict, code, message string) error {
	s.addFailure(job, "review", conflict.EntityType, conflict.EntityID, code, message, conflict.Incoming.Source)
	return apiError(code, message, 409)
}

func (s *Service) refreshJobConflicts(job *ImportJob) {
	pending := 0
	for _, conflictID := range job.ConflictIDs {
		if conflict, ok := s.store.GetConflict(conflictID); ok && conflict.Status == "pending_review" {
			pending++
		}
	}
	if pending > 0 {
		job.Status = ImportStatusPendingReview
		job.ProcessingState = ProcessingAwaitingReview
		job.CompletedAt = nil
		return
	}
	now := s.now().UTC()
	job.CompletedAt = &now
	job.ProcessingState = ProcessingCompleted
	if len(job.Failures) > 0 {
		job.Status = ImportStatusPartial
	} else {
		job.Status = ImportStatusCompleted
	}
}
