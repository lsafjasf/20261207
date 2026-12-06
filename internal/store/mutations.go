package store

import (
	"fmt"

	"datasetreview/internal/domain"
)

// ReplaceSamples overwrites all samples (used after re-clustering) and
// persists the new state to JSON.
func (s *Store) ReplaceSamples(samples []domain.Sample) error {
	s.mu.Lock()
	copied := make([]domain.Sample, len(samples))
	copy(copied, samples)
	s.samples = copied
	s.byID = map[string]int{}
	for i := range s.samples {
		s.byID[s.samples[i].ID] = i
	}
	payload := samplesDoc{Samples: s.samples}
	s.mu.Unlock()

	if err := writeJSON(s.path(samplesFile), payload); err != nil {
		return fmt.Errorf("persist samples: %w", err)
	}
	return nil
}

// Update persists one modified sample and refreshes the in-memory copy.
func (s *Store) Update(sample domain.Sample) error {
	s.mu.Lock()
	idx, ok := s.byID[sample.ID]
	if !ok {
		s.mu.Unlock()
		return ErrNotFound
	}
	s.samples[idx] = sample
	payload := samplesDoc{Samples: s.samples}
	s.mu.Unlock()

	if err := writeJSON(s.path(samplesFile), payload); err != nil {
		return fmt.Errorf("persist samples: %w", err)
	}
	return nil
}

// NextID hands out a stable human-readable sample identifier.
func (s *Store) NextID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	return fmt.Sprintf("img-%04d", s.seq)
}

func (s *Store) path(name string) string {
	return s.dir + "/" + name
}
