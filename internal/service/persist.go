package service

import (
	"mutriage/domain"
	"mutriage/internal/mutation"
)

func (s *Service) hydrate(state *State) error {
	if err := s.changes.Load(state.Changes); err != nil {
		return err
	}
	if err := s.mutation.Load(state.Mutants, state.Results); err != nil {
		return err
	}
	s.runs.Load(state.Runs)
	s.coverage.Load(state.Snapshots)
	s.uncovered.Load(state.Uncovered, state.UncoveredSeq)
	s.triage.Load(state.Triage)
	return nil
}

func collectResults(engine *mutation.Engine,
	mutants []domain.Mutant) map[string][]domain.MutationResult {
	out := make(map[string][]domain.MutationResult, len(mutants))
	for _, m := range mutants {
		history, err := engine.History(m.ID)
		if err != nil || len(history) == 0 {
			continue
		}
		out[m.ID] = history
	}
	return out
}
