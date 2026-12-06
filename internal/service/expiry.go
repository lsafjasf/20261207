package service

import "handoff-gateway/internal/domain"

// refreshExpirations transitions expired leases and grants to terminal expired
// state and records a hash-chained sweep snapshot when anything changed.
func (s *Service) refreshExpirations() error {
	return s.store.Update(func(d *domain.Data) error {
		now := s.Now()
		changed := false
		expiredLeases := make([]string, 0)
		expiredGrants := make([]string, 0)
		systemActor := domain.Actor{ID: "expiry-sweeper", Role: "system"}

		for i := range d.Leases {
			lease := &d.Leases[i]
			if lease.Status != domain.LeaseActive || now.Before(lease.ExpiresAt) {
				continue
			}
			lease.Status = domain.LeaseExpired
			lease.Reason = "lease_expired"
			changed = true
			expiredLeases = append(expiredLeases, lease.ID)
			appendEvent(d, now, systemActor, "lease.expired", lease.RunNumber, lease.HandoffID, lease.ID,
				"revoke", "task lease reached its deadline", map[string]any{"agent_id": lease.AgentID})

			for j := range d.Grants {
				grant := &d.Grants[j]
				if grant.LeaseID != lease.ID || grant.Status != domain.GrantActive {
					continue
				}
				grant.Status = domain.GrantExpired
				revokedAt := now
				grant.RevokedAt = &revokedAt
				grant.RevokeReason = "lease_expired"
				grant.UpdatedAt = now
				expiredGrants = append(expiredGrants, grant.ID)
			}
		}

		for i := range d.Grants {
			grant := &d.Grants[i]
			if grant.Status != domain.GrantActive && grant.Status != domain.GrantConfirmed {
				continue
			}
			if grant.ExpiresAt.IsZero() || now.Before(grant.ExpiresAt) {
				continue
			}
			grant.Status = domain.GrantExpired
			revokedAt := now
			grant.RevokedAt = &revokedAt
			grant.RevokeReason = "authorization_deadline_reached"
			grant.UpdatedAt = now
			changed = true
			expiredGrants = append(expiredGrants, grant.ID)
			appendEvent(d, now, systemActor, "authorization.expired", grant.RunNumber, grant.HandoffID, grant.ID,
				"revoke", "authorization reached its deadline", map[string]any{"memory_id": grant.MemoryID})
		}

		if changed {
			appendSnapshot(d, now, nil, nil, "expiration_sweep", map[string]any{
				"expired_lease_ids":   expiredLeases,
				"expired_grant_ids":   expiredGrants,
				"expired_lease_count": len(expiredLeases),
				"expired_grant_count": len(expiredGrants),
			})
		}
		return nil
	})
}
