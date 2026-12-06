package graph

import (
	"fmt"

	"reviewbatch/internal/domain"
)

// Withdraw pulls a predecessor commit back. Every successor review depending
// on it becomes invalid, and successor commits are marked invalidated while
// preserving their running numbers and history.
func (s *Service) Withdraw(commitID int, source string) error {
	node, ok := s.state.Commits[commitID]
	if !ok {
		return fmt.Errorf("%w: commit #%d", errUnknown, commitID)
	}
	if node.Status != domain.StatusActive {
		return fmt.Errorf("commit #%d is %s, only active commits can be withdrawn", commitID, node.Status)
	}
	node.Status = domain.StatusWithdrawn
	node.UpdatedAt = s.now()

	for _, successor := range s.descendants(commitID) {
		if successor.Status == domain.StatusActive {
			successor.Status = domain.StatusInvalidated
			successor.InvalidatedBy = commitID
			successor.UpdatedAt = s.now()
		}
	}
	s.invalidateReviewsFor(commitID)
	s.archiveAdjustment(domain.AdjustWithdraw, commitID, map[string]any{
		"sha": node.SHA,
	}, source)
	return s.store.Save(s.state)
}

// descendants returns all commits reachable through active parent links.
func (s *Service) descendants(rootID int) []*domain.CommitNode {
	childrenOf := map[int][]int{}
	for _, n := range s.state.Commits {
		for _, pid := range n.ParentIDs {
			childrenOf[pid] = append(childrenOf[pid], n.ID)
		}
	}
	seen := map[int]bool{}
	stack := append([]int(nil), childrenOf[rootID]...)
	out := []*domain.CommitNode{}
	for len(stack) > 0 {
		id := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[id] {
			continue
		}
		seen[id] = true
		if node, ok := s.state.Commits[id]; ok {
			out = append(out, node)
			stack = append(stack, childrenOf[id]...)
		}
	}
	return out
}

// invalidateReviewsFor marks every review containing the withdrawn commit or
// any of its invalidated successors as invalid.
func (s *Service) invalidateReviewsFor(rootID int) {
	invalid := map[int]bool{rootID: true}
	for _, node := range s.descendants(rootID) {
		invalid[node.ID] = true
	}
	for _, review := range s.state.Reviews {
		if review.Status == domain.ReviewMerged {
			continue
		}
		for _, cid := range review.CommitIDs {
			if invalid[cid] {
				review.Status = domain.ReviewInvalid
				review.Reason = fmt.Sprintf("predecessor commit #%d withdrawn", rootID)
				review.UpdatedAt = s.now()
				break
			}
		}
	}
}

// Rebase re-identifies a commit after it was rebased. The new mock SHA is
// matched by PatchID: the old node keeps its running number but is marked
// rebased, and a new node takes its place with refreshed parent links.
func (s *Service) Rebase(commitID int, newSHA, newParentSHA, source string) (*domain.CommitNode, error) {
	old, ok := s.state.Commits[commitID]
	if !ok {
		return nil, fmt.Errorf("%w: commit #%d", errUnknown, commitID)
	}
	mc, ok := s.mock.Get(newSHA)
	if !ok {
		return nil, fmt.Errorf("new sha %q unknown to local mock", newSHA)
	}
	pid := patchIDOf(mc)
	if pid != old.PatchID {
		return nil, fmt.Errorf("patch id mismatch: %q does not re-identify commit #%d", newSHA, commitID)
	}
	now := s.now()
	s.state.Counters.Commit++
	newNode := &domain.CommitNode{
		ID:         s.state.Counters.Commit,
		SHA:        mc.SHA,
		PatchID:    pid,
		Title:      mc.Title,
		Files:      append([]string(nil), mc.Files...),
		PatchOrder: s.mock.PatchOrder(mc.SHA),
		Interface:  mc.Interface,
		Version:    mc.Version,
		Status:     domain.StatusActive,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if newParentSHA != "" {
		newNode.ParentIDs = s.resolveParents([]string{newParentSHA})
	} else {
		newNode.ParentIDs = s.resolveParents(mc.ParentSHAs)
	}
	old.Status = domain.StatusRebased
	old.ReplacedBy = newNode.ID
	old.UpdatedAt = now

	// Successors of the old node now hang off the replacement node.
	for _, node := range s.state.Commits {
		if node.ID == newNode.ID {
			continue
		}
		for i, pid := range node.ParentIDs {
			if pid == old.ID {
				node.ParentIDs[i] = newNode.ID
				node.UpdatedAt = now
			}
		}
	}
	s.state.Commits[newNode.ID] = newNode
	s.archiveAdjustment(domain.AdjustRebase, commitID, map[string]any{
		"old_sha": old.SHA,
		"new_sha": newSHA,
		"new_id":  newNode.ID,
	}, source)
	if err := s.store.Save(s.state); err != nil {
		return nil, err
	}
	return newNode, nil
}

// Requeue clears an invalidated commit once its predecessor chain is healthy
// again, restoring it to active without changing its running number.
func (s *Service) Requeue(commitID int, source string) error {
	node, ok := s.state.Commits[commitID]
	if !ok {
		return fmt.Errorf("%w: commit #%d", errUnknown, commitID)
	}
	if node.Status != domain.StatusInvalidated {
		return fmt.Errorf("commit #%d is %s, only invalidated commits can be requeued", commitID, node.Status)
	}
	node.Status = domain.StatusActive
	node.InvalidatedBy = 0
	node.UpdatedAt = s.now()
	s.archiveAdjustment(domain.AdjustRequeue, commitID, nil, source)
	return s.store.Save(s.state)
}

// SetPriority records a manual priority adjustment used to break ties when
// several commits share a patch order.
func (s *Service) SetPriority(commitID, order int, source string) error {
	node, ok := s.state.Commits[commitID]
	if !ok {
		return fmt.Errorf("%w: commit #%d", errUnknown, commitID)
	}
	old := node.PatchOrder
	node.PatchOrder = order
	node.UpdatedAt = s.now()
	s.archiveAdjustment(domain.AdjustPriority, commitID, map[string]any{
		"old_order": old,
		"new_order": order,
	}, source)
	return s.store.Save(s.state)
}
