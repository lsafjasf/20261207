package service

import (
	"strings"
	"time"

	"handoff-gateway/internal/domain"
)

// FailHandoff terminates a delegation as failed and reclaims task memory
// access. Confirmed-but-inactive grants are revoked and no grant becomes
// active as a result of failure.
func (s *Service) FailHandoff(handoffID string, actor domain.Actor, reason string) (*domain.Handoff, error) {
	if err := requireRole(actor, domain.RoleCoordinator, domain.RoleManager, domain.RoleSecurity, domain.RoleAdmin); err != nil {
		return nil, err
	}
	if strings.TrimSpace(reason) == "" {
		reason = "mock_handoff_failure"
	}
	return s.terminateHandoff(handoffID, actor, domain.HandoffFailed, domain.RunFailed, reason, false)
}

// CompleteHandoff marks the task finished and reclaims all task-scoped recall
// authorizations and leases, including the old source agent's credentials.
func (s *Service) CompleteHandoff(handoffID string, actor domain.Actor) (*domain.Handoff, error) {
	if err := authorizeTaskEnd(actor); err != nil {
		return nil, err
	}
	return s.terminateHandoff(handoffID, actor, domain.HandoffCompleted, domain.RunCompleted, "task_completed", true)
}

// RevokeHandoff is the security emergency path.
func (s *Service) RevokeHandoff(handoffID string, actor domain.Actor, reason string) (*domain.Handoff, error) {
	if err := requireRole(actor, domain.RoleSecurity, domain.RoleAdmin); err != nil {
		return nil, err
	}
	if strings.TrimSpace(reason) == "" {
		reason = "security_revocation"
	}
	return s.terminateHandoff(handoffID, actor, domain.HandoffRevoked, domain.RunRevoked, reason, false)
}

func authorizeTaskEnd(actor domain.Actor) error {
	if err := requireActor(actor); err != nil {
		return err
	}
	switch actor.Role {
	case domain.RoleCoordinator, domain.RoleManager, domain.RoleSecurity, domain.RoleAdmin:
		return nil
	case domain.RoleAgent:
		return nil // The service checks that an agent acts on its own handoff.
	default:
		return permissionError("role %q cannot complete a handoff", actor.Role)
	}
}

func (s *Service) terminateHandoff(handoffID string, actor domain.Actor, status string, runStatus string,
	reason string, releaseLeases bool) (*domain.Handoff, error) {
	var result domain.Handoff
	err := s.store.Update(func(d *domain.Data) error {
		now := s.Now()
		h := findHandoff(d, handoffID)
		if h == nil {
			return notFound("handoff", handoffID)
		}
		if h.Status == status {
			result = *h
			return nil
		}
		if isTerminalStatus(h.Status) {
			return conflictError("handoff %s is already terminal as %s", h.ID, h.Status)
		}
		if actor.Role == domain.RoleAgent && actor.ID != h.TargetAgentID && actor.ID != h.SourceAgentID {
			return permissionError("agent %q cannot terminate handoff %s", actor.ID, h.ID)
		}

		terminatedAt := now
		h.Status = status
		h.TerminationReason = reason
		h.TerminatedAt = &terminatedAt
		h.UpdatedAt = now
		if status == domain.HandoffFailed {
			h.FailureReason = reason
		}

		revokedGrants, closedLeases := revokeTaskAccessLocked(d, h.TaskID, reason, now, releaseLeases)
		for i := range d.Runs {
			run := &d.Runs[i]
			if run.ID == h.RunID {
				run.Status = runStatus
				run.UpdatedAt = now
				run.TerminatedAt = &terminatedAt
				continue
			}
			if run.TaskID == h.TaskID && (run.Status == domain.RunCreated || run.Status == domain.RunRunning) {
				run.Status = runStatus
				run.UpdatedAt = now
				run.TerminatedAt = &terminatedAt
			}
		}

		newActiveForHandoff := 0
		for _, grant := range d.Grants {
			if grant.HandoffID == h.ID && grant.Status == domain.GrantActive {
				newActiveForHandoff++
			}
		}
		kind := mapTerminalSnapshotKind(status)
		hCopy := *h
		appendSnapshot(d, now, findRun(d, h.RunID), &hCopy, kind, map[string]any{
			"status":                           status,
			"reason":                           reason,
			"revoked_authorization_ids":        revokedGrants,
			"closed_lease_ids":                 closedLeases,
			"active_authorization_for_handoff": newActiveForHandoff,
			"authorization_expansion_blocked":  status == domain.HandoffFailed && newActiveForHandoff == 0,
		})
		appendEvent(d, now, actor, "handoff."+string(status), h.RunNumber, h.ID, "handoff", "revoke",
			reason, map[string]any{
				"revoked_grants": revokedGrants, "closed_leases": closedLeases,
				"release_leases": releaseLeases,
			})
		result = *h
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func mapTerminalSnapshotKind(status string) string {
	switch status {
	case domain.HandoffFailed:
		return "handoff_failed"
	case domain.HandoffCompleted:
		return "task_completed"
	case domain.HandoffRevoked:
		return "handoff_revoked"
	default:
		return "handoff_terminated"
	}
}

func revokeTaskAccessLocked(d *domain.Data, taskID, reason string, now time.Time, releaseLeases bool) ([]string, []string) {
	revokedGrants := make([]string, 0)
	closedLeases := make([]string, 0)
	for i := range d.Grants {
		grant := &d.Grants[i]
		if grant.TaskID != taskID {
			continue
		}
		if grant.Status != domain.GrantActive && grant.Status != domain.GrantConfirmed && grant.Status != domain.GrantProposed {
			continue
		}
		grant.Status = domain.GrantRevoked
		revokedAt := now
		grant.RevokedAt = &revokedAt
		grant.RevokeReason = reason
		grant.UpdatedAt = now
		revokedGrants = append(revokedGrants, grant.ID)
	}
	for i := range d.Leases {
		lease := &d.Leases[i]
		if lease.TaskID != taskID {
			continue
		}
		if lease.Status != domain.LeaseActive && lease.Status != domain.LeasePending {
			continue
		}
		if releaseLeases {
			lease.Status = domain.LeaseReleased
			releasedAt := now
			lease.ReleasedAt = &releasedAt
		} else {
			lease.Status = domain.LeaseRevoked
			revokedAt := now
			lease.RevokedAt = &revokedAt
		}
		lease.Reason = reason
		closedLeases = append(closedLeases, lease.ID)
	}
	return revokedGrants, closedLeases
}
