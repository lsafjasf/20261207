// Package memory holds sensitive user memories. Values live only in process
// memory and are never written to any log or audit file.
package memory

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"

	"memshield/internal/mask"
)

// ErrNotFound is returned when a memory ID no longer exists.
var ErrNotFound = errors.New("memory not found")

// Memory is one stored record.
type Memory struct {
	ID        string
	Version   int
	CorrelKey []byte
	Fields    []mask.Field
}

// Snapshot returns a copy of the memory so callers cannot mutate the store.
func (m *Memory) Snapshot() Memory {
	fields := make([]mask.Field, len(m.Fields))
	copy(fields, m.Fields)
	key := make([]byte, len(m.CorrelKey))
	copy(key, m.CorrelKey)
	return Memory{ID: m.ID, Version: m.Version, CorrelKey: key, Fields: fields}
}

// Store is a concurrency-safe in-memory repository.
type Store struct {
	mu      sync.RWMutex
	records map[string]*Memory
}

// NewStore creates an empty store.
func NewStore() *Store {
	return &Store{records: make(map[string]*Memory)}
}

func newID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

// Create stores a new memory and returns its ID and version.
func (s *Store) Create(fields []mask.Field, correlKey []byte) (string, int, error) {
	id, err := newID()
	if err != nil {
		return "", 0, err
	}
	stored := make([]mask.Field, len(fields))
	copy(stored, fields)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.records[id] = &Memory{ID: id, Version: 1, CorrelKey: correlKey, Fields: stored}
	return id, 1, nil
}

// Get returns a snapshot of a memory.
func (s *Store) Get(id string) (Memory, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.records[id]
	if !ok {
		return Memory{}, ErrNotFound
	}
	return rec.Snapshot(), nil
}

// Update replaces the fields and bumps the version.
func (s *Store) Update(id string, fields []mask.Field) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.records[id]
	if !ok {
		return 0, ErrNotFound
	}
	stored := make([]mask.Field, len(fields))
	copy(stored, fields)
	rec.Fields = stored
	rec.Version++
	return rec.Version, nil
}

// Delete permanently removes a memory and wipes its correlation key, breaking
// any link between retained log hashes and future lookups.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.records[id]
	if !ok {
		return ErrNotFound
	}
	for i := range rec.CorrelKey {
		rec.CorrelKey[i] = 0
	}
	delete(s.records, id)
	return nil
}

// Exists reports whether a memory is still present.
func (s *Store) Exists(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.records[id]
	return ok
}
