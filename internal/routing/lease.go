package routing

import (
	"fmt"

	"code-routing/internal/domain"
)

// AcquireLeaseRequest creates a TTL lease on a cached fragment.
type AcquireLeaseRequest struct {
	FragmentID string `json:"fragment_id"`
	Holder     string `json:"holder"`
	Reason     string `json:"reason"`
	TTLSeconds int    `json:"ttl_seconds"`
}

// AcquireLease checks the fragment cache and repository permission before
// issuing a lease. Leases on unusable fragments are refused.
func (s *Service) AcquireLease(req AcquireLeaseRequest) (*domain.Lease, error) {
	s.store.Lock()
	defer s.store.Unlock()

	frag, ok := s.state.Fragments[req.FragmentID]
	if !ok {
		return nil, fmt.Errorf("fragment %s not found", req.FragmentID)
	}
	repo := s.state.Repositories[frag.RepoID]
	if repo == nil || repo.Permission != domain.PermGranted {
		return nil, fmt.Errorf("repository %s permission is %s; lease refused",
			frag.RepoID, safePerm(repo))
	}
	if frag.Status != domain.CacheFresh && frag.Status != domain.CacheStale {
		return nil, fmt.Errorf("fragment %s status %s; lease refused",
			frag.ID, frag.Status)
	}
	if req.Holder == "" {
		return nil, fmt.Errorf("holder is required")
	}
	ttl := req.TTLSeconds
	if ttl <= 0 {
		ttl = 900
	}
	now := s.clock.Now()
	s.state.LeaseSeq++
	lease := &domain.Lease{
		ID:         fmt.Sprintf("lease-%04d", s.state.LeaseSeq),
		FragmentID: frag.ID, RepoID: frag.RepoID, Holder: req.Holder,
		Reason: req.Reason, IssuedAt: now, ExpiresAt: now.Add(ttlDuration(ttl)),
		Status: domain.LeaseActive,
	}
	s.state.Leases[lease.ID] = lease
	frag.LeaseID = lease.ID
	if err := s.persist(); err != nil {
		return nil, err
	}
	return lease, nil
}

// ReleaseLease verifies the holder and active status, then releases it.
func (s *Service) ReleaseLease(leaseID, holder string) (*domain.Lease, error) {
	s.store.Lock()
	defer s.store.Unlock()

	lease, ok := s.state.Leases[leaseID]
	if !ok {
		return nil, fmt.Errorf("lease %s not found", leaseID)
	}
	if lease.Status != domain.LeaseActive {
		return nil, fmt.Errorf("lease %s already %s", leaseID, lease.Status)
	}
	if holder != "" && lease.Holder != holder {
		return nil, fmt.Errorf("lease %s held by %s, not %s",
			leaseID, lease.Holder, holder)
	}
	now := s.clock.Now()
	lease.Status = domain.LeaseReleased
	lease.ReleasedAt = &now
	if frag := s.state.Fragments[lease.FragmentID]; frag != nil &&
		frag.LeaseID == lease.ID {
		frag.LeaseID = ""
	}
	if err := s.persist(); err != nil {
		return nil, err
	}
	return lease, nil
}

// SweepExpiredLeases marks active leases past their expiry as expired.
func (s *Service) SweepExpiredLeases() ([]string, error) {
	s.store.Lock()
	defer s.store.Unlock()

	now := s.clock.Now()
	expired := []string{}
	for _, lease := range s.sortedLeases() {
		if lease.Status == domain.LeaseActive && !now.Before(lease.ExpiresAt) {
			lease.Status = domain.LeaseExpired
			expired = append(expired, lease.ID)
			if frag := s.state.Fragments[lease.FragmentID]; frag != nil &&
				frag.LeaseID == lease.ID {
				frag.LeaseID = ""
			}
		}
	}
	if err := s.persist(); err != nil {
		return nil, err
	}
	return expired, nil
}
