package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"memoryd/internal/model"
)

// Store owns the in-memory state and persists it with an atomic rename.
type Store struct {
	mu        sync.Mutex
	dir       string
	state     *model.State
	statePath string
}

func Open(dir string) (*Store, error) {
	if dir == "" {
		return nil, errors.New("data directory is required")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	for _, sub := range []string{"purges", "history"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return nil, fmt.Errorf("create %s directory: %w", sub, err)
		}
	}

	s := &Store{dir: dir, statePath: filepath.Join(dir, "state.json")}
	data, err := os.ReadFile(s.statePath)
	if errors.Is(err, os.ErrNotExist) {
		s.state = model.NewState()
		if err := s.persistLocked(); err != nil {
			return nil, err
		}
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read state: %w", err)
	}
	var state model.State
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("decode state: %w", err)
	}
	state.EnsureMaps()
	s.state = &state
	return s, nil
}

func (s *Store) Dir() string { return s.dir }

func (s *Store) PurgeDir() string { return filepath.Join(s.dir, "purges") }

func (s *Store) HistoryDir() string { return filepath.Join(s.dir, "history") }

// View runs fn against a deep copy so callers never race with mutations.
func (s *Store) View(fn func(*model.State)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(s.state.Clone())
}

// Update applies fn under the lock, persists the result, and rolls back the
// in-memory state if persistence fails.
func (s *Store) Update(fn func(*model.State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.state.Clone()
	if err := fn(s.state); err != nil {
		s.state = previous
		return err
	}
	if err := s.persistLocked(); err != nil {
		s.state = previous
		return err
	}
	return nil
}

func (s *Store) persistLocked() error {
	return WriteJSONAtomic(s.statePath, s.state)
}

// WriteJSONAtomic writes v to a temporary file in the same directory and
// renames it into place only after the bytes are flushed.
func WriteJSONAtomic(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("encode json: %w", err)
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create parent directory: %w", err)
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tempName := temp.Name()
	cleanup := func() {
		temp.Close()
		os.Remove(tempName)
	}
	if _, err := temp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := temp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := temp.Close(); err != nil {
		os.Remove(tempName)
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tempName, path); err != nil {
		os.Remove(tempName)
		return fmt.Errorf("rename temp file: %w", err)
	}
	return nil
}
