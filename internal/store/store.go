package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"datasetreview/internal/domain"
)

// ErrNotFound is returned when a record does not exist.
var ErrNotFound = errors.New("record not found")

// File names used inside the data directory.
const (
	samplesFile = "samples.json"
	targetsFile = "coverage_targets.json"
	bboxesFile  = "mock_bboxes.json"
)

type samplesDoc struct {
	Samples []domain.Sample `json:"samples"`
}

type targetsDoc struct {
	Targets []domain.CoverageTarget `json:"targets"`
}

type bboxesDoc struct {
	BBoxes []domain.BBox `json:"bboxes"`
}

// Store keeps every dataset record in memory and mirrors mutations back to
// JSON files. A single RWMutex guards all slices and maps.
type Store struct {
	mu sync.RWMutex

	dir     string
	samples []domain.Sample
	targets []domain.CoverageTarget
	bboxes  []domain.BBox

	byID map[string]int
	seq  int
}

// Open loads every JSON file under dir. Missing sample/target files are
// tolerated on first run; the mock bbox file must exist.
func Open(dir string) (*Store, error) {
	s := &Store{dir: dir, byID: map[string]int{}}

	var sf samplesDoc
	if err := readJSON(filepath.Join(dir, samplesFile), &sf); err != nil {
		return nil, err
	}
	s.samples = sf.Samples

	var tf targetsDoc
	if err := readJSON(filepath.Join(dir, targetsFile), &tf); err != nil {
		return nil, err
	}
	s.targets = tf.Targets

	var bf bboxesDoc
	if err := readJSON(filepath.Join(dir, bboxesFile), &bf); err != nil {
		return nil, err
	}
	s.bboxes = bf.BBoxes

	for i := range s.samples {
		s.byID[s.samples[i].ID] = i
	}
	s.seq = len(s.samples)
	return s, nil
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read %s: %w", path, err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

// writeJSON serializes to a temp file then renames it into place so readers
// never observe a partially written JSON document.
func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Samples returns a deep copy of every sample.
func (s *Store) Samples() []domain.Sample {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.Sample, len(s.samples))
	copy(out, s.samples)
	return out
}

// Get returns a copy of one sample.
func (s *Store) Get(id string) (domain.Sample, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	idx, ok := s.byID[id]
	if !ok {
		return domain.Sample{}, ErrNotFound
	}
	return s.samples[idx], nil
}

// Targets returns the configured coverage targets.
func (s *Store) Targets() []domain.CoverageTarget {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.CoverageTarget, len(s.targets))
	copy(out, s.targets)
	return out
}

// BBoxes returns all mocked bounding boxes.
func (s *Store) BBoxes() []domain.BBox {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.BBox, len(s.bboxes))
	copy(out, s.bboxes)
	return out
}

// BBoxesFor returns the mocked bounding boxes for one sample.
func (s *Store) BBoxesFor(sampleID string) []domain.BBox {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []domain.BBox
	for _, b := range s.bboxes {
		if b.SampleID == sampleID {
			out = append(out, b)
		}
	}
	return out
}
