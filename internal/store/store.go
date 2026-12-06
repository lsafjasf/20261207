package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"memorytrace/internal/domain"
)

// Store persists the complete state as one JSON document. A single file avoids
// cross-table partial writes. Every save is a temp-file + rename replacement.
type Store struct {
	mu   sync.RWMutex
	dir  string
	path string
}

func New(dir string) *Store {
	return &Store{
		dir:  dir,
		path: filepath.Join(dir, "state.json"),
	}
}

func (s *Store) Path() string { return s.path }

// Load returns a normalized empty state when the file does not exist yet.
func (s *Store) Load() (*domain.State, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	raw, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return normalize(&domain.State{}), nil
	}
	if err != nil {
		return nil, fmt.Errorf("read state: %w", err)
	}
	var st domain.State
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, fmt.Errorf("parse state: %w", err)
	}
	return normalize(&st), nil
}

func normalize(st *domain.State) *domain.State {
	if st.SchemaVersion == "" {
		st.SchemaVersion = domain.SchemaVersion
	}
	if st.Counters == nil {
		st.Counters = map[string]int{}
	}
	if st.Sources == nil {
		st.Sources = []*domain.Source{}
	}
	if st.Memories == nil {
		st.Memories = []*domain.Memory{}
	}
	if st.Answers == nil {
		st.Answers = []*domain.Answer{}
	}
	if st.Leases == nil {
		st.Leases = []*domain.Lease{}
	}
	if st.Archives == nil {
		st.Archives = []*domain.Archive{}
	}
	if st.Regenerations == nil {
		st.Regenerations = []*domain.RegenerationRun{}
	}
	if st.Reviews == nil {
		st.Reviews = []*domain.ReviewEvent{}
	}
	if st.Audit == nil {
		st.Audit = []*domain.AuditEvent{}
	}
	return st
}

func (s *Store) Save(st *domain.State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked(st)
}

func (s *Store) saveLocked(st *domain.State) error {
	if st.SchemaVersion == "" {
		st.SchemaVersion = domain.SchemaVersion
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("mkdir state dir: %w", err)
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	tmp, err := os.CreateTemp(s.dir, "state-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp state: %w", err)
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp state: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp state: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp state: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("rename state: %w", err)
	}
	return nil
}
