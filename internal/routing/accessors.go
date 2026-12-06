package routing

import (
	"fmt"
	"sort"

	"code-routing/internal/domain"
)

// GrantRepository restores access. Deleted fragments stay deleted (they
// must be re-read from the mock corpus on demand); the permission change
// is still recorded so stale results can be re-evaluated.
func (s *Service) GrantRepository(repoID string) (*domain.Repository, error) {
	s.store.Lock()
	defer s.store.Unlock()

	repo, ok := s.state.Repositories[repoID]
	if !ok {
		return nil, errNotFound("repository", repoID)
	}
	now := s.clock.Now()
	repo.Permission = domain.PermGranted
	repo.RevokedAt = nil
	repo.RevokeReason = ""
	s.state.PermSeq++
	s.state.PermissionEvents = append(s.state.PermissionEvents, domain.PermissionEvent{
		ID: fmt.Sprintf("perm-%04d", s.state.PermSeq), RepoID: repoID,
		Action: domain.PermGranted, At: now, Sequence: s.state.PermSeq,
	})
	if err := s.persist(); err != nil {
		return nil, err
	}
	return repo, nil
}

// Repositories returns repositories sorted by ID.
func (s *Service) Repositories() []*domain.Repository {
	s.store.RLock()
	defer s.store.RUnlock()
	out := make([]*domain.Repository, 0, len(s.state.Repositories))
	for _, repo := range s.state.Repositories {
		out = append(out, repo)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Fragments returns cached fragments sorted by ID.
func (s *Service) Fragments() []*domain.Fragment {
	s.store.RLock()
	defer s.store.RUnlock()
	out := make([]*domain.Fragment, 0, len(s.state.Fragments))
	for _, frag := range s.state.Fragments {
		out = append(out, frag)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Queries returns all query records in creation order.
func (s *Service) Queries() []domain.QueryRecord {
	s.store.RLock()
	defer s.store.RUnlock()
	out := make([]domain.QueryRecord, len(s.state.Queries))
	copy(out, s.state.Queries)
	return out
}

// Gaps returns gaps sorted by ID.
func (s *Service) Gaps() []*domain.Gap {
	s.store.RLock()
	defer s.store.RUnlock()
	return s.sortedGaps()
}

// Leases returns leases sorted by ID.
func (s *Service) Leases() []*domain.Lease {
	s.store.RLock()
	defer s.store.RUnlock()
	return s.sortedLeases()
}

// References returns the cross-repository edges.
func (s *Service) References() []domain.CrossRepoReference {
	s.store.RLock()
	defer s.store.RUnlock()
	out := make([]domain.CrossRepoReference, len(s.state.References))
	copy(out, s.state.References)
	return out
}

// Questions returns questions sorted by ID.
func (s *Service) Questions() []domain.Question {
	s.store.RLock()
	defer s.store.RUnlock()
	out := make([]domain.Question, 0, len(s.state.Questions))
	for _, q := range s.state.Questions {
		out = append(out, q)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// PermissionEvents returns the append-only permission audit trail.
func (s *Service) PermissionEvents() []domain.PermissionEvent {
	s.store.RLock()
	defer s.store.RUnlock()
	out := make([]domain.PermissionEvent, len(s.state.PermissionEvents))
	copy(out, s.state.PermissionEvents)
	return out
}
