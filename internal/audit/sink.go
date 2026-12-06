package audit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Sink persists an append-only event collection to a single JSON array file.
// Writes are atomic (temp file + rename) and serialized, so a crash never
// leaves a half-written audit file.
type Sink[T any] struct {
	mu     sync.Mutex
	path   string
	events []T
}

// OpenSink loads any existing events from path.
func OpenSink[T any](path string) (*Sink[T], error) {
	s := &Sink[T]{path: path}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &s.events); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Append records one event and rewrites the JSON file atomically.
func (s *Sink[T]) Append(event T) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, event)
	return s.flushLocked()
}

// All returns a copy of every stored event.
func (s *Sink[T]) All() []T {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]T, len(s.events))
	copy(out, s.events)
	return out
}

// RewriteLocked replaces the whole collection (used by the deletion sweep) and
// persists it atomically.
func (s *Sink[T]) Rewrite(events []T) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = make([]T, len(events))
	copy(s.events, events)
	return s.flushLocked()
}

func (s *Sink[T]) flushLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o750); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(s.events, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, encoded, 0o640); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
