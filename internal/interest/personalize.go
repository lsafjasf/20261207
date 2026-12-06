package interest

import (
	"fmt"
	"sort"
	"time"
)

// ContextResponse is the personalization payload. Only tags in PhaseEnabled
// can appear here; every other phase is filtered and the denial is logged.
type ContextResponse struct {
	UserID       string   `json:"userId"`
	CacheVersion int      `json:"cacheVersion"`
	Tags         []string `json:"tags"`
	DeniedCount  int      `json:"deniedCount"`
}

// PersonalizationContext builds the tags allowed to feed personalization.
//
// Inferred, merely authorized (not enabled), disabled and revoked tags are
// excluded by construction; each exclusion appends a usage record so the
// "never used without authorization" guarantee is auditable.
func (s *Service) PersonalizationContext(userID string) (ContextResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.clock.Now()
	res := ContextResponse{UserID: userID, CacheVersion: s.journal.CacheVersion, Tags: []string{}}
	var eligible []*Item

	for _, it := range s.journal.Items {
		if it.UserID != userID {
			continue
		}
		if it.Phase == PhaseEnabled {
			eligible = append(eligible, it)
			continue
		}
		res.DeniedCount++
		s.journal.Usage = append(s.journal.Usage, UsageRecord{
			ID:        s.idLocked("use"),
			ItemID:    it.ID,
			UserID:    userID,
			Tag:       it.Tag,
			Action:    "context-request",
			Allowed:   false,
			Reason:    "phase-" + string(it.Phase),
			CreatedAt: now,
		})
	}

	sort.Slice(eligible, func(i, j int) bool { return eligible[i].Tag < eligible[j].Tag })
	for _, it := range eligible {
		res.Tags = append(res.Tags, it.Tag)
		s.journal.Usage = append(s.journal.Usage, UsageRecord{
			ID:        s.idLocked("use"),
			ItemID:    it.ID,
			UserID:    userID,
			Tag:       it.Tag,
			Action:    "context-request",
			Allowed:   true,
			Reason:    "enabled",
			CreatedAt: now,
		})
	}
	if err := s.persistLocked(); err != nil {
		return ContextResponse{}, err
	}
	return res, nil
}

// UsageHistory returns the usage ledger for one user, denials included.
func (s *Service) UsageHistory(userID string) []UsageRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]UsageRecord, 0)
	for _, rec := range s.journal.Usage {
		if rec.UserID == userID {
			out = append(out, rec)
		}
	}
	return out
}

// AcquireLease grants a time-bounded resource hold for an enabled tag.
// Any non-enabled phase is refused: a cache entry can never be created for
// an unauthorized or revoked tag.
func (s *Service) AcquireLease(userID, itemID, resource string, ttl time.Duration) (Lease, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	it, err := s.ownedItemLocked(itemID, userID)
	if err != nil {
		return Lease{}, err
	}
	if it.Phase != PhaseEnabled {
		return Lease{}, fmt.Errorf("%w: lease requires enabled phase, got %s",
			ErrPhaseConflict, it.Phase)
	}
	now := s.clock.Now()
	lease := &Lease{
		ID:        s.idLocked("lease"),
		ItemID:    it.ID,
		UserID:    userID,
		Resource:  resource,
		ExpiresAt: now.Add(ttl),
		CreatedAt: now,
	}
	s.journal.Leases[lease.ID] = lease
	if err := s.persistLocked(); err != nil {
		return Lease{}, err
	}
	return *lease, nil
}

// ReleaseLease marks a lease released, as long as it is still active.
func (s *Service) ReleaseLease(userID, leaseID, reason string) (Lease, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	lease, ok := s.journal.Leases[leaseID]
	if !ok {
		return Lease{}, ErrLeaseNotFound
	}
	if lease.UserID != userID {
		return Lease{}, ErrWrongUser
	}
	if lease.Released {
		return *lease, nil
	}
	now := s.clock.Now()
	lease.Released = true
	lease.ReleaseReason = reason
	lease.ReleasedAt = &now
	if err := s.persistLocked(); err != nil {
		return Lease{}, err
	}
	return *lease, nil
}

// ActiveLeases returns leases that are neither explicitly released nor
// expired. Expiry is evaluated against the injected clock.
func (s *Service) ActiveLeases(userID string) []Lease {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now()
	out := make([]Lease, 0)
	for _, lease := range s.journal.Leases {
		if lease.UserID != userID || lease.Released || !lease.ExpiresAt.After(now) {
			continue
		}
		out = append(out, *lease)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
