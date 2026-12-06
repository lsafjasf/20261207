package adr

import (
	"errors"
	"fmt"
	"reflect"
	"time"
)

var (
	ErrNotFound     = errors.New("adr: decision not found")
	ErrDeprecated   = errors.New("adr: decision is deprecated")
	ErrBadStatus    = errors.New("adr: invalid status")
	ErrBadReference = errors.New("adr: referenced decision does not exist")
)

// CreateInput carries the fields of a new decision's first version.
type CreateInput struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Context      string   `json:"context"`
	Decision     string   `json:"decision"`
	Consequences string   `json:"consequences"`
	Status       Status   `json:"status"`
	Options      []Option `json:"options"`
	References   []string `json:"references"`
	Reason       string   `json:"reason"`
}

func (s *Service) Create(in CreateInput) (*Decision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if in.ID == "" {
		in.ID = s.nextID("adr")
	}
	if _, exists := s.decisions[in.ID]; exists {
		return nil, fmt.Errorf("adr: decision %s already exists", in.ID)
	}
	if in.Status == "" {
		in.Status = StatusProposed
	}
	if !in.Status.Valid() {
		return nil, ErrBadStatus
	}
	if err := s.checkReferences(in.References); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	d := &Decision{ID: in.ID, Current: 1}
	d.Versions = []Snapshot{s.buildSnapshot(1, in, now)}
	d.History = []HistoryEvent{{
		Kind: "created", Message: "decision created", Reason: in.Reason,
		ToStatus: in.Status, At: now,
	}}
	s.decisions[d.ID] = d
	if err := s.persistDecisions(); err != nil {
		delete(s.decisions, d.ID)
		return nil, err
	}
	return d, nil
}

func (s *Service) Get(id string) (*Decision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.decisions[id]
	if !ok {
		return nil, ErrNotFound
	}
	return clone(d), nil
}

// List returns all decisions sorted by ID.
func (s *Service) List() []*Decision {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Decision, 0, len(s.decisions))
	for _, d := range s.decisions {
		out = append(out, clone(d))
	}
	sortByID(out)
	return out
}

// VersionView returns one immutable version. Deprecated decisions remain readable.
func (s *Service) VersionView(id string, version int) (*Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.decisions[id]
	if !ok {
		return nil, ErrNotFound
	}
	if version < 1 || version > len(d.Versions) {
		return nil, fmt.Errorf("%w: version %d", ErrNotFound, version)
	}
	snap := d.Versions[version-1]
	return &snap, nil
}

func (s *Service) buildSnapshot(v int, in CreateInput, now time.Time) Snapshot {
	opts := make([]Option, len(in.Options))
	for i, o := range in.Options {
		if o.Summary == "" && s.summarizer != nil {
			o.Summary = s.summarizer.Summarize(o)
		}
		opts[i] = o
	}
	refs := append([]string(nil), in.References...)
	return Snapshot{
		Version: v, Title: in.Title, Context: in.Context, Decision: in.Decision,
		Consequences: in.Consequences, Status: in.Status, Options: opts,
		References: refs, CreatedAt: now, Reason: in.Reason,
	}
}

func (s *Service) checkReferences(refs []string) error {
	for _, ref := range refs {
		if _, ok := s.decisions[ref]; !ok {
			return fmt.Errorf("%w: %s", ErrBadReference, ref)
		}
	}
	return nil
}

// Diff computes the field-level change scope between two versions.
func Diff(a, b Snapshot) []FieldDiff {
	fields := []struct {
		name string
		x, y any
	}{
		{"title", a.Title, b.Title},
		{"context", a.Context, b.Context},
		{"decision", a.Decision, b.Decision},
		{"consequences", a.Consequences, b.Consequences},
		{"status", a.Status, b.Status},
		{"options", a.Options, b.Options},
		{"references", a.References, b.References},
		{"reason", a.Reason, b.Reason},
	}
	var diffs []FieldDiff
	for _, f := range fields {
		if !reflect.DeepEqual(f.x, f.y) {
			diffs = append(diffs, FieldDiff{Field: f.name, Before: f.x, After: f.y})
		}
	}
	return diffs
}
