package graph

import (
	"fmt"
	"sort"

	"reviewbatch/internal/domain"
)

// PlanReviews rebuilds reviews from the current active graph. Reviews are
// partitioned by service interface version; within one version, commits
// connected by dependency or file overlap share a review, while disconnected
// components become independently mergeable reviews.
func (s *Service) PlanReviews() ([]*domain.Review, error) {
	active := s.activeCommits()
	groups := map[string][]*domain.CommitNode{}
	for _, node := range active {
		key := node.Interface + "@" + node.Version
		groups[key] = append(groups[key], node)
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	planned := []*domain.Review{}
	for _, key := range keys {
		nodes := groups[key]
		components := s.connectedComponents(nodes)
		for _, component := range components {
			review, err := s.buildReview(key, component)
			if err != nil {
				return nil, err
			}
			planned = append(planned, review)
		}
	}

	// Replace prior open/blocked/invalid reviews; merged reviews are retained.
	for id, review := range s.state.Reviews {
		if review.Status != domain.ReviewMerged {
			delete(s.state.Reviews, id)
		}
	}
	for _, review := range planned {
		s.state.Reviews[review.ID] = review
	}
	if err := s.store.Save(s.state); err != nil {
		return nil, err
	}
	return planned, nil
}

// connectedComponents splits same-version nodes over an undirected graph whose
// edges are explicit parent links and overlapping file changes.
func (s *Service) connectedComponents(nodes []*domain.CommitNode) [][]*domain.CommitNode {
	byID := map[int]*domain.CommitNode{}
	adj := map[int][]int{}
	for _, node := range nodes {
		byID[node.ID] = node
		adj[node.ID] = []int{}
	}
	for _, node := range nodes {
		for _, pid := range node.ParentIDs {
			if _, ok := byID[pid]; ok {
				adj[node.ID] = append(adj[node.ID], pid)
				adj[pid] = append(adj[pid], node.ID)
			}
		}
	}
	for i := 0; i < len(nodes); i++ {
		for j := i + 1; j < len(nodes); j++ {
			a, b := nodes[i], nodes[j]
			if files := s.mock.Overlap(a.SHA, b.SHA); len(files) > 0 {
				adj[a.ID] = append(adj[a.ID], b.ID)
				adj[b.ID] = append(adj[b.ID], a.ID)
			}
		}
	}
	seen := map[int]bool{}
	out := [][]*domain.CommitNode{}
	for _, node := range nodes {
		if seen[node.ID] {
			continue
		}
		component := []*domain.CommitNode{}
		stack := []int{node.ID}
		for len(stack) > 0 {
			id := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if seen[id] {
				continue
			}
			seen[id] = true
			component = append(component, byID[id])
			stack = append(stack, adj[id]...)
		}
		sort.Slice(component, func(i, j int) bool {
			return component[i].PatchOrder < component[j].PatchOrder
		})
		out = append(out, component)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i][0].PatchOrder < out[j][0].PatchOrder
	})
	return out
}

func (s *Service) buildReview(versionKey string, component []*domain.CommitNode) (*domain.Review, error) {
	if len(component) == 0 {
		return nil, fmt.Errorf("empty review component")
	}
	head := component[0]
	s.state.Counters.Review++
	ids := make([]int, 0, len(component))
	blocked := false
	for _, node := range component {
		ids = append(ids, node.ID)
		for _, pid := range node.ParentIDs {
			parent, ok := s.state.Commits[pid]
			if !ok {
				continue
			}
			if parent.Status == domain.StatusInvalidated || parent.Status == domain.StatusWithdrawn {
				blocked = true
			}
		}
	}
	status := domain.ReviewMergeable
	reason := ""
	if blocked {
		status = domain.ReviewBlocked
		reason = "depends on a withdrawn or invalidated predecessor"
	}
	return &domain.Review{
		ID:          fmt.Sprintf("rev-%d", s.state.Counters.Review),
		Interface:   head.Interface,
		Version:     head.Version,
		CommitIDs:   ids,
		Status:      status,
		Independent: !blocked,
		Reason:      reason,
		CreatedAt:   s.now(),
		UpdatedAt:   s.now(),
	}, nil
}

// Reviews returns all archived reviews in creation order.
func (s *Service) Reviews() []*domain.Review {
	out := make([]*domain.Review, 0, len(s.state.Reviews))
	for _, review := range s.state.Reviews {
		out = append(out, review)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
