package service

import (
	"handoff-gateway/internal/domain"
)

// CreateHandoff allocates the monotonic run number, persists the trimmed
// checklist and excluded-memory reasons, and records the first snapshot.
func (s *Service) CreateHandoff(req HandoffRequest) (*domain.Handoff, error) {
	if err := authorizeCreate(req.Actor, req.SourceAgentID); err != nil {
		return nil, err
	}
	ttl := req.TTL()
	var created domain.Handoff
	err := s.store.Update(func(d *domain.Data) error {
		now := s.Now()
		items, excluded, err := buildChecklist(d, req, now, ttl)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return validationError("no eligible memories remain after trimming for task %q", req.TaskID)
		}

		d.Meta.RunSequence++
		runNumber := d.Meta.RunSequence
		run := domain.Run{
			ID:            newID("run"),
			Number:        runNumber,
			TaskID:        req.TaskID,
			SourceAgentID: req.SourceAgentID,
			TargetAgentID: req.TargetAgentID,
			Status:        domain.RunCreated,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		h := domain.Handoff{
			ID:            newID("handoff"),
			RunID:         run.ID,
			RunNumber:     runNumber,
			TaskID:        req.TaskID,
			SourceAgentID: req.SourceAgentID,
			TargetAgentID: req.TargetAgentID,
			Status:        domain.HandoffDraft,
			Checklist:     items,
			Excluded:      excluded,
			GrantIDs:      []string{},
			LeaseTTL:      ttl,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		run.HandoffID = h.ID
		d.Runs = append(d.Runs, run)
		d.Handoffs = append(d.Handoffs, h)

		runCopy := d.Runs[len(d.Runs)-1]
		hCopy := d.Handoffs[len(d.Handoffs)-1]
		appendSnapshot(d, now, &runCopy, &hCopy, "handoff_created", map[string]any{
			"status":            h.Status,
			"item_count":        len(h.Checklist),
			"excluded_count":    len(h.Excluded),
			"lease_ttl_seconds": int64(ttl.Seconds()),
		})
		appendEvent(d, now, req.Actor, "handoff.created", runNumber, h.ID, "handoff", "allow",
			"handoff checklist created after memory trimming", map[string]any{
				"task_id": req.TaskID, "source_agent": req.SourceAgentID,
				"target_agent": req.TargetAgentID, "items": len(items),
				"excluded": len(excluded),
			})
		created = h
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &created, nil
}

func authorizeCreate(actor domain.Actor, sourceAgentID string) error {
	if err := requireActor(actor); err != nil {
		return err
	}
	switch actor.Role {
	case domain.RoleCoordinator, domain.RoleManager, domain.RoleAdmin:
		return nil
	case domain.RoleAgent:
		if actor.ID == sourceAgentID {
			return nil
		}
	}
	return permissionError("actor %q cannot create a handoff for source %q", actor.ID, sourceAgentID)
}
