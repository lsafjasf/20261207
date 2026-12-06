// Package store persists handoff domain records as pretty JSON files.
//
// Each collection has its own file. Writes go through a temporary file,
// fsync, and atomic rename; a single mutex serializes service workflows.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"handoff-gateway/internal/domain"
)

// Store is the JSON-backed repository for all handoff state.
type Store struct {
	mu    sync.RWMutex
	dir   string
	clock domain.Clock
	data  domain.Data
}

// Open loads all JSON collections from dir, creating it when needed.
func Open(dir string, clock domain.Clock) (*Store, error) {
	if clock == nil {
		clock = domain.RealClock{}
	}
	if dir == "" {
		dir = "."
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data directory %q: %w", dir, err)
	}
	s := &Store{dir: dir, clock: clock}
	if err := s.load(); err != nil {
		return nil, err
	}
	if s.data.Meta.SchemaVersion == 0 {
		s.data.Meta.SchemaVersion = domain.SchemaVersion
	}
	ensureSlices(&s.data)
	return s, nil
}

// Dir returns the configured data directory.
func (s *Store) Dir() string { return s.dir }

// Now returns the injectable current time.
func (s *Store) Now() time.Time { return s.clock.Now() }

// View runs a read-only callback against the current state.
func (s *Store) View(fn func(*domain.Data) error) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return fn(&s.data)
}

// Update runs a mutating callback and atomically persists every collection.
// Persistence happens only when the callback returns nil.
func (s *Store) Update(fn func(*domain.Data) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(&s.data); err != nil {
		return err
	}
	ensureSlices(&s.data)
	return s.persistLocked()
}

func ensureSlices(d *domain.Data) {
	if d.Agents == nil {
		d.Agents = []domain.Agent{}
	}
	if d.Memories == nil {
		d.Memories = []domain.Memory{}
	}
	if d.Runs == nil {
		d.Runs = []domain.Run{}
	}
	if d.Handoffs == nil {
		d.Handoffs = []domain.Handoff{}
	}
	if d.Grants == nil {
		d.Grants = []domain.Grant{}
	}
	if d.Leases == nil {
		d.Leases = []domain.Lease{}
	}
	if d.Snapshots == nil {
		d.Snapshots = []domain.Snapshot{}
	}
	if d.Events == nil {
		d.Events = []domain.Event{}
	}
}

type jsonFile struct {
	name  string
	value any
}

func (s *Store) files() []jsonFile {
	return []jsonFile{
		{"meta.json", &s.data.Meta},
		{"agents.json", &s.data.Agents},
		{"memories.json", &s.data.Memories},
		{"runs.json", &s.data.Runs},
		{"handoffs.json", &s.data.Handoffs},
		{"authorizations.json", &s.data.Grants},
		{"leases.json", &s.data.Leases},
		{"snapshots.json", &s.data.Snapshots},
		{"audit-events.json", &s.data.Events},
	}
}

func (s *Store) load() error {
	for _, f := range s.files() {
		path := filepath.Join(s.dir, f.name)
		raw, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read %s: %w", f.name, err)
		}
		if len(bytesTrimSpace(raw)) == 0 {
			continue
		}
		if err := json.Unmarshal(raw, f.value); err != nil {
			return fmt.Errorf("parse %s: %w", f.name, err)
		}
	}
	return nil
}

func bytesTrimSpace(b []byte) []byte {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\n' || b[0] == '\r' || b[0] == '\t') {
		b = b[1:]
	}
	return b
}

func (s *Store) persistLocked() error {
	for _, f := range s.files() {
		if err := writeJSONAtomic(filepath.Join(s.dir, f.name), f.value); err != nil {
			return err
		}
	}
	return nil
}

// WriteJSONAtomic marshals v and replaces path atomically.
func WriteJSONAtomic(path string, v any) error {
	return writeJSONAtomic(path, v)
}

func writeJSONAtomic(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create directory for %s: %w", filepath.Base(path), err)
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", filepath.Base(path), err)
	}
	raw = append(raw, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-"+filepath.Base(path)+"-*")
	if err != nil {
		return fmt.Errorf("create temp for %s: %w", filepath.Base(path), err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync %s: %w", filepath.Base(path), err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close %s: %w", filepath.Base(path), err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace %s: %w", filepath.Base(path), err)
	}
	return nil
}
