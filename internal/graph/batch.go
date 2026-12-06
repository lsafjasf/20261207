package graph

import (
	"fmt"
	"sort"

	"reviewbatch/internal/domain"
)

// CreateBatch groups every mergeable review of one service interface version
// into a new versioned batch. The batch number is monotonic and survives any
// later rollback.
func (s *Service) CreateBatch(serviceInterface, version string) (*domain.Batch, error) {
	candidates := []*domain.Review{}
	for _, review := range s.state.Reviews {
		if review.Interface != serviceInterface || review.Version != version {
			continue
		}
		if review.Status == domain.ReviewMerged {
			continue
		}
		if review.Status != domain.ReviewMergeable {
			return nil, fmt.Errorf("review %s is %s: %s", review.ID, review.Status, review.Reason)
		}
		candidates = append(candidates, review)
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf("no mergeable reviews for %s@%s", serviceInterface, version)
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].ID < candidates[j].ID })

	reviewIDs := []string{}
	commitSet := map[int]bool{}
	for _, review := range candidates {
		reviewIDs = append(reviewIDs, review.ID)
		for _, cid := range review.CommitIDs {
			commitSet[cid] = true
		}
	}
	s.state.Counters.Batch++
	batch := &domain.Batch{
		Number:      s.state.Counters.Batch,
		Interface:   serviceInterface,
		Version:     version,
		ReviewIDs:   reviewIDs,
		CommitOrder: s.topoOrder(commitSet),
		Status:      domain.BatchPrepared,
		Applied:     []int{},
		CreatedAt:   s.now(),
		UpdatedAt:   s.now(),
	}
	s.state.Batches[batch.Number] = batch
	if err := s.store.Save(s.state); err != nil {
		return nil, err
	}
	return batch, nil
}

// topoOrder orders selected commits so parents precede children; ties break on
// the mock-supplied patch order, then on running number for determinism.
func (s *Service) topoOrder(commitSet map[int]bool) []int {
	indegree := map[int]int{}
	children := map[int][]int{}
	for id := range commitSet {
		indegree[id] = 0
	}
	for id := range commitSet {
		node := s.state.Commits[id]
		for _, pid := range node.ParentIDs {
			if commitSet[pid] {
				indegree[id]++
				children[pid] = append(children[pid], id)
			}
		}
	}
	ready := []int{}
	for id, degree := range indegree {
		if degree == 0 {
			ready = append(ready, id)
		}
	}
	sort.Slice(ready, s.lessCommit(ready))
	out := []int{}
	for len(ready) > 0 {
		id := ready[0]
		ready = ready[1:]
		out = append(out, id)
		for _, child := range children[id] {
			indegree[child]--
			if indegree[child] == 0 {
				ready = append(ready, child)
				sort.Slice(ready, s.lessCommit(ready))
			}
		}
	}
	return out
}

func (s *Service) lessCommit(ids []int) func(i, j int) bool {
	return func(i, j int) bool {
		a, b := s.state.Commits[ids[i]], s.state.Commits[ids[j]]
		if a.PatchOrder != b.PatchOrder {
			return a.PatchOrder < b.PatchOrder
		}
		return a.ID < b.ID
	}
}

// MergeBatch applies commits in their planned order. On failure only the
// current commit is rolled back: its pre-merge snapshot is archived, its status
// is restored, and the batch number, earlier applied commits and processing
// state are all retained for a later retry.
func (s *Service) MergeBatch(batchNo int, source string) (*domain.Batch, error) {
	batch, ok := s.state.Batches[batchNo]
	if !ok {
		return nil, fmt.Errorf("%w: batch #%d", errUnknown, batchNo)
	}
	if batch.Status == domain.BatchRunning {
		return nil, fmt.Errorf("batch #%d is already running", batchNo)
	}
	batch.Status = domain.BatchRunning
	batch.UpdatedAt = s.now()

	applied := map[int]bool{}
	for _, id := range batch.Applied {
		applied[id] = true
	}
	for _, commitID := range batch.CommitOrder {
		if applied[commitID] {
			continue
		}
		node := s.state.Commits[commitID]
		before := *node
		node.Status = domain.StatusMerged
		node.UpdatedAt = s.now()
		if err := s.merger(batchNo, node); err != nil {
			// Single-commit rollback: undo just this commit, keep everything else.
			restored := before
			restored.UpdatedAt = s.now()
			s.state.Commits[commitID] = &restored
			s.archiveRollback(batchNo, commitID, &before, source)
			batch.Status = domain.BatchFailed
			batch.FailedCommit = commitID
			batch.Failure = err.Error()
			batch.UpdatedAt = s.now()
			if saveErr := s.store.Save(s.state); saveErr != nil {
				return nil, saveErr
			}
			return batch, fmt.Errorf("batch #%d failed on commit #%d: %w", batchNo, commitID, err)
		}
		batch.Applied = append(batch.Applied, commitID)
		batch.UpdatedAt = s.now()
		if err := s.store.Save(s.state); err != nil {
			return nil, err
		}
	}

	for _, reviewID := range batch.ReviewIDs {
		if review, ok := s.state.Reviews[reviewID]; ok {
			review.Status = domain.ReviewMerged
			review.UpdatedAt = s.now()
		}
	}
	batch.Status = domain.BatchCompleted
	batch.UpdatedAt = s.now()
	if err := s.store.Save(s.state); err != nil {
		return nil, err
	}
	return batch, nil
}

// Batch fetches an archived batch.
func (s *Service) Batch(no int) (*domain.Batch, error) {
	batch, ok := s.state.Batches[no]
	if !ok {
		return nil, fmt.Errorf("%w: batch #%d", errUnknown, no)
	}
	return batch, nil
}

// Batches lists batches ordered by their preserved running numbers.
func (s *Service) Batches() []*domain.Batch {
	out := make([]*domain.Batch, 0, len(s.state.Batches))
	for _, batch := range s.state.Batches {
		out = append(out, batch)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Number < out[j].Number })
	return out
}
