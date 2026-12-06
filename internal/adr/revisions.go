package adr

import (
	"fmt"
	"time"
)

// UpdateInput revises a decision by appending a new immutable version.
type UpdateInput struct {
	Title        string   `json:"title"`
	Context      string   `json:"context"`
	Decision     string   `json:"decision"`
	Consequences string   `json:"consequences"`
	Status       Status   `json:"status"`
	Options      []Option `json:"options"`
	References   []string `json:"references"`
	Reason       string   `json:"reason"`
}

func (s *Service) Update(id string, in UpdateInput) (*Decision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decisions[id]
	if !ok {
		return nil, ErrNotFound
	}
	prev := d.Latest()
	if prev.Status == StatusDeprecated {
		return nil, ErrDeprecated
	}
	if in.Status == "" {
		in.Status = prev.Status
	}
	if !in.Status.Valid() {
		return nil, ErrBadStatus
	}
	if err := s.checkReferences(in.References); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	createIn := CreateInput{
		Title: in.Title, Context: in.Context, Decision: in.Decision,
		Consequences: in.Consequences, Status: in.Status, Options: in.Options,
		References: in.References, Reason: in.Reason,
	}
	next := s.buildSnapshot(len(d.Versions)+1, createIn, now)
	diffs := Diff(prev, next)

	d.Versions = append(d.Versions, next)
	d.Current = len(d.Versions)
	d.History = append(d.History, HistoryEvent{
		Kind: "revised", Message: fmt.Sprintf("version %d created", next.Version),
		Reason: in.Reason, FromStatus: prev.Status, ToStatus: next.Status,
		Diffs: diffs, At: now,
	})
	if err := s.persistDecisions(); err != nil {
		return nil, err
	}
	return clone(d), nil
}

// Rollback re-applies an earlier version as a brand-new version.
// No prior version, reason or history event is ever deleted.
func (s *Service) Rollback(id string, targetVersion int, reason string) (*Decision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decisions[id]
	if !ok {
		return nil, ErrNotFound
	}
	if targetVersion < 1 || targetVersion > len(d.Versions) {
		return nil, fmt.Errorf("%w: version %d", ErrNotFound, targetVersion)
	}
	prev := d.Latest()
	if prev.Status == StatusDeprecated {
		return nil, ErrDeprecated
	}

	target := d.Versions[targetVersion-1]
	now := time.Now().UTC()
	target.Version = len(d.Versions) + 1
	target.CreatedAt = now
	target.Status = StatusAccepted
	target.Reason = reason
	diffs := Diff(prev, target)

	d.Versions = append(d.Versions, target)
	d.Current = len(d.Versions)
	d.History = append(d.History, HistoryEvent{
		Kind:    "rollback",
		Message: fmt.Sprintf("rolled back to content of version %d", targetVersion),
		Reason:  reason, FromStatus: prev.Status, ToStatus: target.Status,
		Diffs: diffs, At: now,
	})
	if err := s.persistDecisions(); err != nil {
		return nil, err
	}
	return clone(d), nil
}

// Deprecate marks the latest version deprecated. The decision stays fully
// readable through its history link and all prior versions are retained.
func (s *Service) Deprecate(id, reason string) (*Decision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decisions[id]
	if !ok {
		return nil, ErrNotFound
	}
	if reason == "" {
		return nil, fmt.Errorf("adr: deprecation reason is required")
	}
	prev := d.Latest()
	if prev.Status == StatusDeprecated {
		return nil, ErrDeprecated
	}

	now := time.Now().UTC()
	next := prev
	next.Version = len(d.Versions) + 1
	next.CreatedAt = now
	next.Status = StatusDeprecated
	next.Reason = reason
	diffs := Diff(prev, next)

	d.Versions = append(d.Versions, next)
	d.Current = len(d.Versions)
	nowCopy := now
	d.DeprecatedAt = &nowCopy
	d.History = append(d.History, HistoryEvent{
		Kind: "deprecated", Message: "decision deprecated", Reason: reason,
		FromStatus: prev.Status, ToStatus: StatusDeprecated, Diffs: diffs, At: now,
	})
	if err := s.persistDecisions(); err != nil {
		return nil, err
	}
	return clone(d), nil
}
