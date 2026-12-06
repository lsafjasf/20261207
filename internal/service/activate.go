package service

import (
	"strings"

	"handoff-gateway/internal/domain"
)

// ActivateHandoff verifies all items and integrity anchors, then issues the
// target task lease and changes confirmed grants to active.
func (s *Service) ActivateHandoff(handoffID string, actor domain.Actor) (*domain.Handoff, error) {
	if err := requireRole(actor, domain.RoleManager, domain.RoleAdmin, domain.RoleCoordinator); err != nil {
		return nil, err
	}
	var result domain.Handoff
	err := s.store.Update(func(d *domain.Data) error {
		now := s.Now()
		h := findHandoff(d, handoffID)
		if h == nil {
			return notFound("handoff", handoffID)
		}
		if h.Status == domain.HandoffSucceeded {
			result = *h
			return nil
		}
		if isTerminalStatus(h.Status) {
			return conflictError("handoff %s is terminal (%s)", h.ID, h.Status)
		}

		report := verifyIntegrity(d, now)
		if !report.OK {
			return snapshotError("cannot activate handoff %s: %s", h.ID, strings.Join(report.Mismatches, "; "))
		}
		pending, rejected := 0, 0
		for _, item := range h.Checklist {
			switch item.Status {
			case domain.ItemPending:
				pending++
			case domain.ItemRejected:
				rejected++
			}
		}
		if rejected > 0 {
			return conflictError("cannot activate handoff %s: %d rejected checklist item(s)", h.ID, rejected)
		}
		if pending > 0 || !allRequiredConfirmed(h) {
			return conflictError("cannot activate handoff %s: %d checklist item(s) still pending", h.ID, pending)
		}

		ttl := h.LeaseTTL
		if ttl <= 0 {
			ttl = DefaultLeaseTTL
		}
		lease := domain.Lease{
			ID:        newID("lease"),
			HandoffID: h.ID,
			RunID:     h.RunID,
			RunNumber: h.RunNumber,
			TaskID:    h.TaskID,
			AgentID:   h.TargetAgentID,
			Resource:  "memory-recall",
			Scopes:    []string{"memory:recall", "task:" + h.TaskID},
			Status:    domain.LeaseActive,
			Source: domain.Source{
				Type: "task_lease", Ref: "handoff:" + h.ID, Author: actor.ID,
				Version: actor.Role, CapturedAt: now,
			},
			IssuedAt:  now,
			ExpiresAt: now.Add(ttl),
		}
		d.Leases = append(d.Leases, lease)
		h.LeaseID = lease.ID

		activeGrantCount := 0
		for i := range h.Checklist {
			item := &h.Checklist[i]
			if item.GrantID == "" {
				return conflictError("confirmed item %s has no authorization record", item.ID)
			}
			grant := findGrant(d, item.GrantID)
			if grant == nil {
				return notFound("grant", item.GrantID)
			}
			if grant.Status != domain.GrantConfirmed {
				return conflictError("grant %s has unexpected status %s", grant.ID, grant.Status)
			}
			grantedAt := now
			grant.Status = domain.GrantActive
			grant.LeaseID = lease.ID
			grant.GrantedAt = &grantedAt
			grant.UpdatedAt = now
			grant.ExpiresAt = minTime(lease.ExpiresAt, item.Deadline)
			activeGrantCount++
		}

		activatedAt := now
		h.Status = domain.HandoffSucceeded
		h.ActivatedAt = &activatedAt
		h.UpdatedAt = now
		if run := findRun(d, h.RunID); run != nil {
			run.Status = domain.RunSucceeded
			run.UpdatedAt = now
		}
		hCopy := *h
		appendSnapshot(d, now, findRun(d, h.RunID), &hCopy, "handoff_succeeded", map[string]any{
			"lease_id":             lease.ID,
			"lease_expires_at":     lease.ExpiresAt,
			"active_authorization": activeGrantCount,
			"run_number":           h.RunNumber,
		})
		appendEvent(d, now, actor, "handoff.activated", h.RunNumber, h.ID, lease.ID, "allow",
			"all checklist items confirmed; target lease and grants active", map[string]any{
				"lease_id": lease.ID, "grant_count": activeGrantCount, "ttl_seconds": int64(ttl.Seconds()),
			})
		result = *h
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}
