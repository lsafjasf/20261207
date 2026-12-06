package adr

import (
	"fmt"
	"strings"
	"time"
)

// CreateOperation registers a segmented operation for one alternative option.
func (s *Service) CreateOperation(in CreateOperationInput) (*Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decisions[in.DecisionID]
	if !ok {
		return nil, ErrNotFound
	}
	var optName string
	for _, v := range d.Versions {
		for _, o := range v.Options {
			if o.ID == in.OptionID {
				optName = o.Name
			}
		}
	}
	if in.OptionID != "" && optName == "" {
		return nil, fmt.Errorf("adr: option %s not found on %s", in.OptionID, in.DecisionID)
	}

	now := time.Now().UTC()
	op := &Operation{
		ID: s.nextID("op"), DecisionID: in.DecisionID, OptionID: in.OptionID,
		OptionName: optName, Status: OpPending, CreatedAt: now, UpdatedAt: now,
	}
	for i, spec := range in.Steps {
		op.Steps = append(op.Steps, Step{
			ID: fmt.Sprintf("s%d", i+1), Name: spec.Name, Kind: spec.Kind,
			Payload: spec.Payload, Status: StepPending,
		})
	}
	s.operations[op.ID] = op
	d.History = append(d.History, HistoryEvent{
		Kind: "operation_created", OperationID: op.ID,
		Message: fmt.Sprintf("segmented operation for option %s", in.OptionID), At: now,
	})
	if err := s.persistOperations(); err != nil {
		delete(s.operations, op.ID)
		return nil, err
	}
	if err := s.persistDecisions(); err != nil {
		return nil, err
	}
	return cloneOp(op), nil
}

// RunStep executes one segment. Failed segments can be retried later; later
// segments stay blocked until every earlier segment has succeeded.
func (s *Service) RunStep(opID, stepID string) (*Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	op, ok := s.operations[opID]
	if !ok {
		return nil, ErrNotFound
	}
	idx := -1
	for i, st := range op.Steps {
		if st.ID == stepID {
			idx = i
		}
	}
	if idx < 0 {
		return nil, fmt.Errorf("%w: step %s", ErrNotFound, stepID)
	}
	for i := 0; i < idx; i++ {
		if op.Steps[i].Status != StepSucceeded {
			return nil, fmt.Errorf("adr: step %s blocked by unfinished step %s", stepID, op.Steps[i].ID)
		}
	}

	now := time.Now().UTC()
	op.Status = OpRunning
	step := &op.Steps[idx]
	step.Status = StepRunning
	step.Attempts++
	step.UpdatedAt = now

	out, err := executeStep(*step)
	step.UpdatedAt = time.Now().UTC()
	if err != nil {
		step.Status = StepFailed
		step.Error = err.Error()
		op.Status = OpFailed
	} else {
		step.Status = StepSucceeded
		step.Error = ""
		step.Output = out
		op.Status = OpSucceeded
		for _, st := range op.Steps {
			if st.Status != StepSucceeded {
				op.Status = OpRunning
				break
			}
		}
	}
	op.UpdatedAt = time.Now().UTC()
	if err := s.persistOperations(); err != nil {
		return nil, err
	}
	return cloneOp(op), nil
}

// GetOperation returns one operation including per-segment failure records.
func (s *Service) GetOperation(id string) (*Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	op, ok := s.operations[id]
	if !ok {
		return nil, ErrNotFound
	}
	return cloneOp(op), nil
}

// CompareAlternatives reports segmented-run progress for every option of a
// decision so alternatives can be compared side by side.
func (s *Service) CompareAlternatives(decisionID string) (*AlternativeComparison, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.decisions[decisionID]; !ok {
		return nil, ErrNotFound
	}
	report := &AlternativeComparison{DecisionID: decisionID}
	for _, op := range s.operations {
		if op.DecisionID != decisionID {
			continue
		}
		r := OptionReport{
			OptionID: op.OptionID, OptionName: op.OptionName,
			OperationID: op.ID, Status: op.Status, Total: len(op.Steps),
		}
		for _, st := range op.Steps {
			switch st.Status {
			case StepSucceeded:
				r.Succeeded++
			case StepFailed:
				r.Failed++
			default:
				r.Pending++
			}
		}
		report.Options = append(report.Options, r)
	}
	return report, nil
}

// executeStep is the local mock executor for a segment. A payload value
// fail=true deterministically produces a failure record for testing retries.
func executeStep(st Step) (string, error) {
	if v := st.Payload["fail"]; strings.EqualFold(v, "true") {
		return "", fmt.Errorf("mock step %q (%s) failed", st.Name, st.Kind)
	}
	return fmt.Sprintf("mock step %q (%s) completed", st.Name, st.Kind), nil
}

func cloneOp(op *Operation) *Operation {
	out := *op
	out.Steps = append([]Step(nil), op.Steps...)
	return &out
}
