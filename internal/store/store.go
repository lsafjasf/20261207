// Package store persists the review service state to human-readable JSON
// archives. Every mutation is written atomically (temp file + rename) so a
// crash never leaves a half-written archive behind.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"reviewbatch/internal/domain"
)

var ErrNotFound = errors.New("record not found")

// File names inside the archive directory.
const (
	FileCommits     = "commits.json"
	FileReviews     = "reviews.json"
	FileBatches     = "batches.json"
	FileRollbacks   = "rollback_points.json"
	FileAdjustments = "manual_adjustments.json"
	FileCounters    = "counters.json"
)

// Counters hold the monotonic running numbers. Counters are never decremented,
// which is what keeps batch numbers stable across rollbacks.
type Counters struct {
	Commit int `json:"commit"`
	Review int `json:"review"`
	Batch  int `json:"batch"`
}

// State is the full on-disk representation of the service.
type State struct {
	Commits     map[int]*domain.CommitNode `json:"commits"`
	Reviews     map[string]*domain.Review  `json:"reviews"`
	Batches     map[int]*domain.Batch      `json:"batches"`
	Rollbacks   []*domain.RollbackPoint    `json:"rollback_points"`
	Adjustments []*domain.ManualAdjustment `json:"manual_adjustments"`
	Counters    Counters                   `json:"counters"`
}

// Store serializes State into separate JSON files under Dir.
type Store struct {
	mu  sync.RWMutex
	Dir string
}

// New opens (or creates) an archive directory.
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create archive dir: %w", err)
	}
	return &Store{Dir: dir}, nil
}

// Load reads every archive file. Missing files yield an empty state.
func (s *Store) Load() (*State, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st := &State{
		Commits:     map[int]*domain.CommitNode{},
		Reviews:     map[string]*domain.Review{},
		Batches:     map[int]*domain.Batch{},
		Rollbacks:   []*domain.RollbackPoint{},
		Adjustments: []*domain.ManualAdjustment{},
	}
	if err := readJSON(filepath.Join(s.Dir, FileCommits), &st.Commits); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(s.Dir, FileReviews), &st.Reviews); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(s.Dir, FileBatches), &st.Batches); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(s.Dir, FileRollbacks), &st.Rollbacks); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(s.Dir, FileAdjustments), &st.Adjustments); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(s.Dir, FileCounters), &st.Counters); err != nil {
		return nil, err
	}
	if st.Rollbacks == nil {
		st.Rollbacks = []*domain.RollbackPoint{}
	}
	if st.Adjustments == nil {
		st.Adjustments = []*domain.ManualAdjustment{}
	}
	return st, nil
}

// Save writes the whole state. Callers must not mutate st while Save runs.
func (s *Store) Save(st *State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	writes := []struct {
		name string
		data any
	}{
		{FileCommits, st.Commits},
		{FileReviews, st.Reviews},
		{FileBatches, st.Batches},
		{FileRollbacks, st.Rollbacks},
		{FileAdjustments, st.Adjustments},
		{FileCounters, st.Counters},
	}
	for _, w := range writes {
		if err := writeAtomic(filepath.Join(s.Dir, w.name), w.data); err != nil {
			return fmt.Errorf("write %s: %w", w.name, err)
		}
	}
	return nil
}

func readJSON(path string, v any) error {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

func writeAtomic(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
