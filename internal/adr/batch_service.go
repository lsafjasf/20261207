package adr

import (
	"fmt"
	"time"
)

// ProcessBatch applies a JSON batch of manual conclusions / deprecations.
// Each item is processed independently; failures never abort the batch and
// the whole batch (including failure records) is persisted as JSON.
func (s *Service) ProcessBatch(in BatchInput) (*Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	b := &Batch{
		ID: s.nextID("batch"), Source: in.Source, Total: len(in.Items),
		Items: append([]BatchItem(nil), in.Items...), CreatedAt: now,
	}

	for i, item := range in.Items {
		res := ItemResult{Index: i, DecisionID: item.DecisionID, Action: item.Action, At: now}
		err := s.applyBatchItem(item, b.ID)
		if err != nil {
			res.Error = err.Error()
			b.Failed++
		} else {
			res.Success = true
			if d, ok := s.decisions[item.DecisionID]; ok {
				res.Version = d.Current
			}
			b.Succeeded++
		}
		b.Results = append(b.Results, res)
		if !res.Success {
			b.FailureLog = append(b.FailureLog, res)
		}
	}

	switch {
	case b.Failed == 0:
		b.Status = "processed"
	case b.Succeeded == 0:
		b.Status = "failed"
	default:
		b.Status = "partial"
	}

	s.batches[b.ID] = b
	if err := s.persistBatches(); err != nil {
		delete(s.batches, b.ID)
		return nil, err
	}
	if err := s.persistDecisions(); err != nil {
		return nil, err
	}
	return b, nil
}

func (s *Service) applyBatchItem(item BatchItem, batchID string) error {
	d, ok := s.decisions[item.DecisionID]
	if !ok {
		return fmt.Errorf("%w: %s", ErrNotFound, item.DecisionID)
	}
	now := time.Now().UTC()
	switch item.Action {
	case "conclude":
		prev := d.Latest()
		status := item.Status
		if status == "" {
			status = StatusAccepted
		}
		if !status.Valid() {
			return ErrBadStatus
		}
		next := prev
		next.Version = len(d.Versions) + 1
		next.CreatedAt = now
		next.Status = status
		next.Reason = item.Conclusion
		diffs := Diff(prev, next)
		d.Versions = append(d.Versions, next)
		d.Current = len(d.Versions)
		d.History = append(d.History, HistoryEvent{
			Kind: "manual_conclusion", Message: "manual conclusion from batch",
			Reason: item.Conclusion, BatchID: batchID,
			FromStatus: prev.Status, ToStatus: status, Diffs: diffs, At: now,
		})
		return nil
	case "deprecate":
		if item.Reason == "" {
			return fmt.Errorf("adr: deprecation reason is required")
		}
		prev := d.Latest()
		if prev.Status == StatusDeprecated {
			return ErrDeprecated
		}
		next := prev
		next.Version = len(d.Versions) + 1
		next.CreatedAt = now
		next.Status = StatusDeprecated
		next.Reason = item.Reason
		diffs := Diff(prev, next)
		d.Versions = append(d.Versions, next)
		d.Current = len(d.Versions)
		depAt := now
		d.DeprecatedAt = &depAt
		d.History = append(d.History, HistoryEvent{
			Kind: "deprecated", Message: "deprecated via batch",
			Reason: item.Reason, BatchID: batchID,
			FromStatus: prev.Status, ToStatus: StatusDeprecated, Diffs: diffs, At: now,
		})
		return nil
	default:
		return fmt.Errorf("adr: unknown batch action %q", item.Action)
	}
}

func (s *Service) GetBatch(id string) (*Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.batches[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *b
	return &cp, nil
}

func (s *Service) ListBatches() []*Batch {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Batch, 0, len(s.batches))
	for _, b := range s.batches {
		cp := *b
		out = append(out, &cp)
	}
	sortBatches(out)
	return out
}

func sortBatches(list []*Batch) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j-1].ID > list[j].ID; j-- {
			list[j-1], list[j] = list[j], list[j-1]
		}
	}
}
