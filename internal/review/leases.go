package review

import (
	"fmt"
	"strings"
	"time"
)

func (s *Service) saveLocked() error {
	if s.store == nil || s.store.Path == "" {
		return nil
	}
	return s.store.Save(s.state)
}

func (s *Service) AcquireLease(request LeaseRequest) (*Lease, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(request.Resource) == "" || strings.TrimSpace(request.Owner) == "" {
		return nil, fmt.Errorf("%w: lease resource and owner are required", ErrInvalid)
	}
	ttl := request.TTLSeconds
	if ttl <= 0 {
		ttl = 3600
	}
	now := s.now().UTC()
	if request.ID != "" {
		for i := range s.state.Leases {
			lease := &s.state.Leases[i]
			if lease.ID != request.ID {
				continue
			}
			if lease.Status == "active" && lease.ExpiresAt.After(now) {
				return cloneViaJSON(lease), nil
			}
			return nil, fmt.Errorf("%w: lease %s is not active", ErrLease, request.ID)
		}
	}
	for i := range s.state.Leases {
		lease := &s.state.Leases[i]
		if lease.Resource == request.Resource && lease.Owner == request.Owner && lease.Status == "active" && lease.ExpiresAt.After(now) {
			return cloneViaJSON(lease), nil
		}
	}
	s.state.FenceCounter++
	lease := Lease{
		LeaseRef: LeaseRef{
			ID:         firstNonEmpty(request.ID, RandomID("lease")),
			Resource:   request.Resource,
			Owner:      request.Owner,
			Fence:      s.state.FenceCounter,
			AcquiredAt: now,
			ExpiresAt:  now.Add(time.Duration(ttl) * time.Second),
		},
		Token:  firstNonEmpty(request.Token, RandomID("ltok")),
		Status: "active",
	}
	s.state.Leases = append(s.state.Leases, lease)
	s.recomputeStatsLocked(now)
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return cloneViaJSON(&lease), nil
}

func (s *Service) RenewLease(id string, ttlSeconds int) (*Lease, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ttlSeconds <= 0 {
		ttlSeconds = 3600
	}
	now := s.now().UTC()
	for i := range s.state.Leases {
		lease := &s.state.Leases[i]
		if lease.ID != id {
			continue
		}
		if lease.Status != "active" || !lease.ExpiresAt.After(now) {
			return nil, fmt.Errorf("%w: lease %s cannot be renewed", ErrLease, id)
		}
		lease.ExpiresAt = now.Add(time.Duration(ttlSeconds) * time.Second)
		s.recomputeStatsLocked(now)
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
		return cloneViaJSON(lease), nil
	}
	return nil, fmt.Errorf("%w: lease %s", ErrNotFound, id)
}

func (s *Service) ReleaseLease(id string) (*Lease, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().UTC()
	for i := range s.state.Leases {
		lease := &s.state.Leases[i]
		if lease.ID != id {
			continue
		}
		lease.Status = "released"
		releasedAt := now
		lease.ReleasedAt = &releasedAt
		s.recomputeStatsLocked(now)
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
		return cloneViaJSON(lease), nil
	}
	return nil, fmt.Errorf("%w: lease %s", ErrNotFound, id)
}

func (s *Service) ListLeases() []Lease {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Lease{}, s.state.Leases...)
}

func (s *Service) activeLeaseRefLocked(id, resource string) (*LeaseRef, error) {
	if strings.TrimSpace(id) == "" {
		return nil, nil
	}
	now := s.now().UTC()
	for i := range s.state.Leases {
		lease := &s.state.Leases[i]
		if lease.ID != id {
			continue
		}
		if lease.Status != "active" || !lease.ExpiresAt.After(now) {
			return nil, fmt.Errorf("%w: lease %s is expired or released", ErrLease, id)
		}
		if resource != "" && lease.Resource != resource {
			return nil, fmt.Errorf("%w: lease %s does not own %s", ErrLease, id, resource)
		}
		ref := lease.LeaseRef
		return &ref, nil
	}
	return nil, fmt.Errorf("%w: lease %s not found", ErrLease, id)
}
