// Package store persists the service state as a small set of JSON files.
// Every aggregate (correction versions, locks, rollback points, append-only
// history, pending recompute list, reports, graph and objects) is written
// atomically via temp-file rename so a crash never leaves a half-written
// record.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/lsafjasf/20261207/internal/graph"
	"github.com/lsafjasf/20261207/internal/model"
)

// File names for the JSON records required by the scenario.
const (
	FileGraph       = "graph.json"
	FileObjects     = "objects.json"
	FilePreferences = "preferences.json"
	FileCorrections = "corrections.json"
	FileLocks       = "locks.json"
	FileRollbacks   = "rollback_points.json"
	FileHistory     = "history.json"
	FilePending     = "pending_recompute.json"
	FileReports     = "reconcile_reports.json"
)

// managedFiles is the full set owned by the store.
var managedFiles = []string{
	FileGraph, FileObjects, FilePreferences, FileCorrections, FileLocks,
	FileRollbacks, FileHistory, FilePending, FileReports,
}

// State is the in-memory aggregate persisted by the store.
type State struct {
	Seq         int                          `json:"seq"`
	Graph       *graph.Graph                 `json:"graph"`
	Objects     map[string]*model.Object     `json:"objects"`
	Preferences map[string]*model.Preference `json:"preferences"`
	Corrections []model.Correction           `json:"corrections"`
	Locks       []model.Lock                 `json:"locks"`
	Rollbacks   []model.RollbackPoint        `json:"rollback_points"`
	History     []model.HistoryEvent         `json:"history"`
	Pending     []model.PendingItem          `json:"pending_recompute"`
	Reports     []model.ReconcileReport      `json:"reports"`
}

// Store is a mutex-guarded JSON file repository.
type Store struct {
	dir string
	mu  sync.Mutex
	st  State
}

// Open loads (or initialises) the store in dir.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir %q: %w", dir, err)
	}
	s := &Store{dir: dir}
	s.st.Graph = graph.New()
	s.st.Objects = map[string]*model.Object{}
	s.st.Preferences = map[string]*model.Preference{}
	if err := s.loadAll(); err != nil {
		return nil, err
	}
	return s, nil
}

// Dir returns the data directory.
func (s *Store) Dir() string { return s.dir }

// Reset removes all managed JSON files and returns to empty state.
func (s *Store) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, name := range managedFiles {
		if err := os.Remove(filepath.Join(s.dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	s.st = State{Graph: graph.New(), Objects: map[string]*model.Object{}, Preferences: map[string]*model.Preference{}}
	return nil
}

// Update runs fn against the state under the write lock and persists every
// JSON aggregate afterwards.
func (s *Store) Update(fn func(*State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(&s.st); err != nil {
		return err
	}
	return s.persistLocked()
}

// View runs fn against the state under the read lock. fn must not mutate.
func (s *Store) View(fn func(*State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fn(&s.st)
}

// NextID returns a stable prefixed id backed by the global sequence.
func (s *Store) NextID(prefix string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.st.Seq++
	return fmt.Sprintf("%s-%04d", prefix, s.st.Seq)
}

func (s *Store) loadAll() error {
	load := func(name string, dst any) error {
		path := filepath.Join(s.dir, name)
		data, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		if len(data) == 0 {
			return nil
		}
		if err := json.Unmarshal(data, dst); err != nil {
			return fmt.Errorf("parse %s: %w", name, err)
		}
		return nil
	}
	if err := load(FileGraph, &s.st.Graph); err != nil {
		return err
	}
	if s.st.Graph == nil {
		s.st.Graph = graph.New()
	}
	if err := load(FileObjects, &s.st.Objects); err != nil {
		return err
	}
	if s.st.Objects == nil {
		s.st.Objects = map[string]*model.Object{}
	}
	if err := load(FilePreferences, &s.st.Preferences); err != nil {
		return err
	}
	if s.st.Preferences == nil {
		s.st.Preferences = map[string]*model.Preference{}
	}
	if err := load(FileCorrections, &s.st.Corrections); err != nil {
		return err
	}
	if err := load(FileLocks, &s.st.Locks); err != nil {
		return err
	}
	if err := load(FileRollbacks, &s.st.Rollbacks); err != nil {
		return err
	}
	if err := load(FileHistory, &s.st.History); err != nil {
		return err
	}
	if err := load(FilePending, &s.st.Pending); err != nil {
		return err
	}
	return load(FileReports, &s.st.Reports)
}

func (s *Store) persistLocked() error {
	files := []struct {
		name string
		v    any
	}{
		{FileGraph, s.st.Graph},
		{FileObjects, s.st.Objects},
		{FilePreferences, s.st.Preferences},
		{FileCorrections, s.st.Corrections},
		{FileLocks, s.st.Locks},
		{FileRollbacks, s.st.Rollbacks},
		{FileHistory, s.st.History},
		{FilePending, s.st.Pending},
		{FileReports, s.st.Reports},
	}
	for _, f := range files {
		if err := writeJSONAtomic(filepath.Join(s.dir, f.name), f.v); err != nil {
			return fmt.Errorf("persist %s: %w", f.name, err)
		}
	}
	return nil
}

func writeJSONAtomic(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
