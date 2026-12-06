package memory

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// File names for the JSON ledgers. Each collection is one JSON array file.
const (
	fileSessions   = "sessions.json"
	fileMemories   = "memories.json"
	fileConflicts  = "conflicts.json"
	fileOperations = "operations.json"
	fileHistory    = "history.json"
	fileFailures   = "failures.json"
)

// Store is a tiny JSON-file persistence layer. Writes are atomic: data is
// marshalled to a temp file in the same directory, fsynced and renamed over
// the target so a crash never leaves a half-written ledger.
type Store struct {
	dir string
}

// NewStore ensures the data directory exists.
func NewStore(dir string) (*Store, error) {
	if dir == "" {
		dir = "."
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir %q: %w", dir, err)
	}
	return &Store{dir: dir}, nil
}

// Dir returns the backing directory.
func (s *Store) Dir() string { return s.dir }

// Path returns the full path of a ledger file.
func (s *Store) Path(name string) string { return filepath.Join(s.dir, name) }

// ReadJSON loads a JSON file into v. A missing file is not an error: v keeps
// its zero value so callers can start from an empty ledger.
func (s *Store) ReadJSON(name string, v any) error {
	data, err := os.ReadFile(s.Path(name))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read %s: %w", name, err)
	}
	if len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("parse %s: %w", name, err)
	}
	return nil
}

// WriteJSON atomically writes v as indented JSON.
func (s *Store) WriteJSON(name string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", name, err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(s.dir, ". "+name+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp for %s: %w", name, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after a successful rename

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp for %s: %w", name, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp for %s: %w", name, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp for %s: %w", name, err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return fmt.Errorf("chmod temp for %s: %w", name, err)
	}
	if err := os.Rename(tmpName, s.Path(name)); err != nil {
		return fmt.Errorf("rename %s: %w", name, err)
	}
	return nil
}

// RemoveLedgers deletes all known ledger files. The mock replay uses it to
// start a deterministic scenario from an empty store.
func (s *Store) RemoveLedgers() error {
	for _, name := range []string{fileSessions, fileMemories, fileConflicts, fileOperations, fileHistory, fileFailures} {
		if err := os.Remove(s.Path(name)); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove %s: %w", name, err)
		}
	}
	return nil
}
