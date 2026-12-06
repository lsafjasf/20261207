package commit

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"commitd/internal/store"
)

// Summarizer abstracts the local change-summary source so the service
// stays independent of the concrete mock.
type Summarizer interface {
	FetchChangeUnits(repo string) []ChangeUnit
	BuildCandidate(id string, units []ChangeUnit) Candidate
}

var (
	ErrNotFound       = errors.New("not found")
	ErrConflict       = errors.New("invalid state transition")
	ErrValidation     = errors.New("validation failed")
	ErrUnknownTest    = errors.New("cannot report a non-executed test as passing")
	ErrNoSources      = errors.New("merge needs at least one submitted proposal")
	ErrSegmentMissing = errors.New("segment key not found")
)

// state is the full document persisted to StateFile.
type state struct {
	ChangeUnits map[string]*ChangeUnit   `json:"changeUnits"`
	Candidates  map[string]*Candidate    `json:"candidates"`
	Proposals   map[string]*Proposal     `json:"proposals"`
	Merged      map[string]*MergedCommit `json:"merged"`
	Seq         int                      `json:"seq"`
}

func newState() *state {
	return &state{
		ChangeUnits: map[string]*ChangeUnit{},
		Candidates:  map[string]*Candidate{},
		Proposals:   map[string]*Proposal{},
		Merged:      map[string]*MergedCommit{},
	}
}

// Service owns the domain logic and serializes all mutations.
type Service struct {
	mu    sync.Mutex
	store *store.Store
	summ  Summarizer
	st    *state
	now   func() time.Time
}

func NewService(st *store.Store, summ Summarizer) (*Service, error) {
	s := &Service{
		store: st,
		summ:  summ,
		st:    newState(),
		now:   func() time.Time { return time.Now().UTC() },
	}
	if err := s.store.Load(store.StateFile, s.st); err != nil {
		return nil, fmt.Errorf("load state: %w", err)
	}
	if s.st.ChangeUnits == nil {
		s.st = newState()
	}
	return s, nil
}

// NewServiceWithClock is used by tests to inject a fixed clock.
func NewServiceWithClock(st *store.Store, summ Summarizer, now func() time.Time) (*Service, error) {
	s, err := NewService(st, summ)
	if err != nil {
		return nil, err
	}
	s.now = now
	return s, nil
}

func (s *Service) nextID(prefix string) string {
	s.st.Seq++
	return fmt.Sprintf("%s-%04d", prefix, s.st.Seq)
}

func (s *Service) persistLocked() error {
	return s.store.Save(store.StateFile, s.st)
}

// RefreshChanges pulls change units for a repo from the local mock and
// stores them as the factual basis for later candidates.
func (s *Service) RefreshChanges(repo string) ([]ChangeUnit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	units := s.summ.FetchChangeUnits(repo)
	for i := range units {
		u := units[i]
		s.st.ChangeUnits[u.ID] = &u
	}
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return units, nil
}

// ListChangeUnits returns observed change units sorted by ID.
func (s *Service) ListChangeUnits() []ChangeUnit {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ChangeUnit, 0, len(s.st.ChangeUnits))
	for _, u := range s.st.ChangeUnits {
		out = append(out, *u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// GenerateCandidates builds one candidate per requested change-unit set.
func (s *Service) GenerateCandidates(unitIDs [][]string) ([]Candidate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	created := make([]Candidate, 0, len(unitIDs))
	for _, ids := range unitIDs {
		units, err := s.resolveUnits(ids)
		if err != nil {
			return nil, err
		}
		cand := s.summ.BuildCandidate(s.nextID("cand"), units)
		if err := ValidateCandidate(cand); err != nil {
			return nil, err
		}
		s.st.Candidates[cand.ID] = &cand
		created = append(created, cand)
	}
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return created, nil
}

func (s *Service) resolveUnits(ids []string) ([]ChangeUnit, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("%w: no change units selected", ErrValidation)
	}
	units := make([]ChangeUnit, 0, len(ids))
	for _, id := range ids {
		u, ok := s.st.ChangeUnits[id]
		if !ok {
			return nil, fmt.Errorf("%w: change unit %s", ErrNotFound, id)
		}
		units = append(units, *u)
	}
	return units, nil
}

// ValidateCandidate enforces the core honesty rule: generated content
// must never mark a test as passed when it was not actually executed.
func ValidateCandidate(c Candidate) error {
	for _, claim := range c.TestClaims {
		if claim.Status == TestPassed {
			// A passed claim is only valid with explicit executed evidence.
			if claim.Evidence == "" || strings.Contains(strings.ToLower(claim.Evidence), "unknown") {
				return fmt.Errorf("%w: %s", ErrUnknownTest, claim.TestName)
			}
		}
	}
	return nil
}
