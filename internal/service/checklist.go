package service

import (
	"fmt"

	"handoff-gateway/internal/domain"
)

// ItemAction is the actor and optional note for one checklist decision.
type ItemAction struct {
	Actor domain.Actor `json:"actor"`
	Note  string       `json:"note,omitempty"`
}

// ConfirmItem confirms exactly one checklist item. A confirmed item creates a
// persisted authorization record in confirmed state; it is not recallable
// until the whole handoff is activated and a lease is issued.
func (s *Service) ConfirmItem(handoffID, itemID string, action ItemAction) (*domain.Handoff, error) {
	if err := requireRole(action.Actor, domain.RoleManager, domain.RoleAdmin, domain.RoleCoordinator); err != nil {
		return nil, err
	}
	var result domain.Handoff
	err := s.store.Update(func(d *domain.Data) error {
		now := s.Now()
		h := findHandoff(d, handoffID)
		if h == nil {
			return notFound("handoff", handoffID)
		}
		if isTerminalStatus(h.Status) {
			return conflictError("handoff %s is terminal (%s)", h.ID, h.Status)
		}
		item := findItem(h, itemID)
		if item == nil {
			return notFound("checklist item", itemID)
		}
		if item.Status == domain.ItemConfirmed {
			result = *h
			return nil
		}
		if item.Status == domain.ItemRejected {
			return conflictError("checklist item %s was rejected", itemID)
		}
		memory := findMemory(d, item.MemoryID)
		if memory == nil {
			return notFound("memory", item.MemoryID)
		}
		if !memory.AvailableAt(now) {
			return conflictError("memory %s is no longer available", memory.ID)
		}

		confirmedBy := action.Actor
		confirmedAt := now
		item.Status = domain.ItemConfirmed
		item.Note = action.Note
		item.ConfirmedBy = &confirmedBy
		item.ConfirmedAt = &confirmedAt
		if h.Status == domain.HandoffDraft {
			h.Status = domain.HandoffConfirming
		}

		grant := domain.Grant{
			ID:            newID("grant"),
			HandoffID:     h.ID,
			RunID:         h.RunID,
			RunNumber:     h.RunNumber,
			TaskID:        h.TaskID,
			AgentID:       h.TargetAgentID,
			MemoryID:      item.MemoryID,
			MemoryVersion: item.MemoryVersion,
			Scopes:        append([]string(nil), item.Scopes...),
			Access:        "recall",
			Status:        domain.GrantConfirmed,
			Source: domain.Source{
				Type:       "management_confirmation",
				Ref:        fmt.Sprintf("handoff:%s/item:%s", h.ID, item.ID),
				Author:     action.Actor.ID,
				Version:    action.Actor.Role,
				CapturedAt: now,
			},
			MemorySource: item.Source,
			CreatedAt:    now,
			UpdatedAt:    now,
			ConfirmedAt:  &confirmedAt,
			ExpiresAt:    item.Deadline,
		}
		d.Grants = append(d.Grants, grant)
		h.GrantIDs = append(h.GrantIDs, grant.ID)
		item.GrantID = grant.ID
		if allRequiredConfirmed(h) {
			h.Status = domain.HandoffReady
		}
		h.UpdatedAt = now

		hCopy := *h
		appendSnapshot(d, now, findRun(d, h.RunID), &hCopy, "item_confirmed", map[string]any{
			"item_id":         item.ID,
			"memory_id":       item.MemoryID,
			"grant_id":        grant.ID,
			"confirmed_by":    action.Actor.ID,
			"confirmed_count": countItemStatus(h, domain.ItemConfirmed),
			"handoff_status":  h.Status,
		})
		appendEvent(d, now, action.Actor, "checklist.item_confirmed", h.RunNumber, h.ID, item.ID,
			"allow", "checklist item confirmed; grant remains inactive until activation", map[string]any{
				"memory_id": item.MemoryID, "grant_id": grant.ID, "note": action.Note,
			})
		result = *h
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// RejectItem records a stepwise rejection. A rejected required item prevents
// activation until the handoff is terminated and recreated.
func (s *Service) RejectItem(handoffID, itemID string, action ItemAction) (*domain.Handoff, error) {
	if err := requireRole(action.Actor, domain.RoleManager, domain.RoleAdmin, domain.RoleCoordinator); err != nil {
		return nil, err
	}
	var result domain.Handoff
	err := s.store.Update(func(d *domain.Data) error {
		now := s.Now()
		h := findHandoff(d, handoffID)
		if h == nil {
			return notFound("handoff", handoffID)
		}
		if isTerminalStatus(h.Status) {
			return conflictError("handoff %s is terminal (%s)", h.ID, h.Status)
		}
		item := findItem(h, itemID)
		if item == nil {
			return notFound("checklist item", itemID)
		}
		if item.Status == domain.ItemRejected {
			result = *h
			return nil
		}
		if item.Status == domain.ItemConfirmed {
			return conflictError("confirmed item %s cannot be rejected without revoking the handoff", itemID)
		}
		decidedBy := action.Actor
		decidedAt := now
		item.Status = domain.ItemRejected
		item.Note = action.Note
		item.ConfirmedBy = &decidedBy
		item.ConfirmedAt = &decidedAt
		if h.Status == domain.HandoffDraft {
			h.Status = domain.HandoffConfirming
		}
		h.UpdatedAt = now
		hCopy := *h
		appendSnapshot(d, now, findRun(d, h.RunID), &hCopy, "item_rejected", map[string]any{
			"item_id": item.ID, "memory_id": item.MemoryID, "rejected_by": action.Actor.ID,
		})
		appendEvent(d, now, action.Actor, "checklist.item_rejected", h.RunNumber, h.ID, item.ID,
			"deny", action.Note, map[string]any{"memory_id": item.MemoryID})
		result = *h
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func countItemStatus(h *domain.Handoff, status string) int {
	count := 0
	for _, item := range h.Checklist {
		if item.Status == status {
			count++
		}
	}
	return count
}
