package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"code-routing/internal/domain"
)

// File names for the per-collection JSON persistence.
const (
	fileRepos      = "repositories.json"
	fileFragments  = "fragments.json"
	fileLeases     = "leases.json"
	fileRefs       = "cross_repo_refs.json"
	fileQuestions  = "questions.json"
	fileQueries    = "query_records.json"
	fileGaps       = "gaps.json"
	filePermEvents = "permission_events.json"
)

// State is the aggregate persisted across the JSON files.
type State struct {
	Repositories     map[string]*domain.Repository `json:"repositories"`
	Fragments        map[string]*domain.Fragment   `json:"fragments"`
	Leases           map[string]*domain.Lease      `json:"leases"`
	References       []domain.CrossRepoReference   `json:"references"`
	Questions        map[string]domain.Question    `json:"questions"`
	Queries          []domain.QueryRecord          `json:"queries"`
	Gaps             map[string]*domain.Gap        `json:"gaps"`
	PermissionEvents []domain.PermissionEvent      `json:"permission_events"`
	GapSeq           int                           `json:"gap_seq"`
	QuerySeq         int                           `json:"query_seq"`
	PermSeq          int                           `json:"perm_seq"`
	LeaseSeq         int                           `json:"lease_seq"`
	Seeded           bool                          `json:"seeded"`
}

// Store serializes all state changes and atomically writes each JSON
// collection file through a temp file plus rename.
type Store struct {
	mu  sync.RWMutex
	dir string
}

func New(dir string) *Store {
	return &Store{dir: filepath.Clean(dir)}
}

func (s *Store) Dir() string { return s.dir }

func (s *Store) Lock()    { s.mu.Lock() }
func (s *Store) Unlock()  { s.mu.Unlock() }
func (s *Store) RLock()   { s.mu.RLock() }
func (s *Store) RUnlock() { s.mu.RUnlock() }

// NewState returns an empty, initialized aggregate.
func NewState() *State {
	return &State{
		Repositories: map[string]*domain.Repository{},
		Fragments:    map[string]*domain.Fragment{},
		Leases:       map[string]*domain.Lease{},
		Questions:    map[string]domain.Question{},
		Gaps:         map[string]*domain.Gap{},
	}
}

// Load reads every collection file. Missing files mean a fresh state.
func (s *Store) Load() (*State, error) {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	st := NewState()
	if err := loadFile(s.dir, fileRepos, &st.Repositories); err != nil {
		return nil, err
	}
	if err := loadFile(s.dir, fileFragments, &st.Fragments); err != nil {
		return nil, err
	}
	if err := loadFile(s.dir, fileLeases, &st.Leases); err != nil {
		return nil, err
	}
	if err := loadFile(s.dir, fileRefs, &st.References); err != nil {
		return nil, err
	}
	if err := loadFile(s.dir, fileQuestions, &st.Questions); err != nil {
		return nil, err
	}
	if err := loadFile(s.dir, fileQueries, &st.Queries); err != nil {
		return nil, err
	}
	if err := loadFile(s.dir, fileGaps, &st.Gaps); err != nil {
		return nil, err
	}
	if err := loadFile(s.dir, filePermEvents, &st.PermissionEvents); err != nil {
		return nil, err
	}
	return st, nil
}

func loadFile(dir, name string, v any) error {
	path := filepath.Join(dir, name)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("decode %s: %w", name, err)
	}
	return nil
}
