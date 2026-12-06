// Package graph maintains the commit graph, reacts to withdrawals and rebases,
// and archives every manual action and rollback point as JSON records.
package graph

import (
	"fmt"
	"time"

	"reviewbatch/internal/domain"
	"reviewbatch/internal/mock"
	"reviewbatch/internal/store"
)

// Clock allows tests to freeze time.
type Clock func() time.Time

// Service owns the in-memory graph and its JSON archive.
type Service struct {
	store  *store.Store
	mock   *mock.Provider
	now    Clock
	state  *store.State
	merger MergeFunc
}

// MergeFunc simulates applying a commit within a running batch. Returning an
// error triggers the single-commit rollback path.
type MergeFunc func(batchNo int, node *domain.CommitNode) error

// New wires a service against an archive directory and local mock provider.
func New(ar *store.Store, mp *mock.Provider, merger MergeFunc) (*Service, error) {
	st, err := ar.Load()
	if err != nil {
		return nil, err
	}
	if merger == nil {
		merger = defaultMerger
	}
	return &Service{
		store:  ar,
		mock:   mp,
		now:    time.Now,
		state:  st,
		merger: merger,
	}, nil
}

// WithClock overrides time generation, mainly for tests.
func (s *Service) WithClock(c Clock) *Service {
	s.now = c
	return s
}

// State exposes the archived state for read-only inspection.
func (s *Service) State() *store.State { return s.state }

// Mock exposes the local mock provider so the API layer can seed data.
func (s *Service) Mock() *mock.Provider { return s.mock }

// Register imports a SHA from the local mock into the maintained graph. The
// running number is assigned once and never reused.
func (s *Service) Register(sha, source string) (*domain.CommitNode, error) {
	mc, ok := s.mock.Get(sha)
	if !ok {
		return nil, fmt.Errorf("sha %q unknown to local mock", sha)
	}
	for _, node := range s.state.Commits {
		if node.SHA == sha && node.Status != domain.StatusRebased {
			return nil, fmt.Errorf("sha %q already registered as commit #%d", sha, node.ID)
		}
	}
	s.state.Counters.Commit++
	now := s.now()
	node := &domain.CommitNode{
		ID:         s.state.Counters.Commit,
		SHA:        mc.SHA,
		PatchID:    mock.PatchID(*mc),
		Title:      mc.Title,
		Files:      append([]string(nil), mc.Files...),
		PatchOrder: s.mock.PatchOrder(mc.SHA),
		Interface:  mc.Interface,
		Version:    mc.Version,
		Status:     domain.StatusActive,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	node.ParentIDs = s.resolveParents(mc.ParentSHAs)
	s.state.Commits[node.ID] = node
	if err := s.store.Save(s.state); err != nil {
		return nil, err
	}
	return node, nil
}

// resolveParents maps mock parent SHAs to the current active graph nodes.
func (s *Service) resolveParents(parentSHAs []string) []int {
	ids := []int{}
	for _, psha := range parentSHAs {
		for _, node := range s.activeCommits() {
			if node.SHA == psha {
				ids = append(ids, node.ID)
			}
		}
	}
	return ids
}

func (s *Service) activeCommits() []*domain.CommitNode {
	out := []*domain.CommitNode{}
	for _, node := range s.state.Commits {
		if node.Status == domain.StatusActive {
			out = append(out, node)
		}
	}
	return out
}

func defaultMerger(int, *domain.CommitNode) error { return nil }
