package review

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// Data is the whole persisted state of the service.
type Data struct {
	Rules    map[string]*Rule    `json:"rules"`
	Comments map[string]*Comment `json:"comments"`
	Fixes    map[string]*Fix     `json:"fixes"`
	Audit    []AuditEntry        `json:"audit"`
	Reruns   []RerunJob          `json:"reruns"`
}

func newData() *Data {
	return &Data{
		Rules:    map[string]*Rule{},
		Comments: map[string]*Comment{},
		Fixes:    map[string]*Fix{},
	}
}

// Store persists Data as one JSON document per data file, written
// atomically. Existing files keep their current permissions; new files
// are created with 0600.
type Store struct {
	mu   sync.Mutex
	path string
	data *Data
}

// OpenStore loads the JSON file at path, or starts empty if it does
// not exist yet.
func OpenStore(path string) (*Store, error) {
	s := &Store{path: path, data: newData()}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read store: %w", err)
	}
	if len(raw) == 0 {
		return s, nil
	}
	if err := json.Unmarshal(raw, s.data); err != nil {
		return nil, fmt.Errorf("parse store: %w", err)
	}
	if s.data.Rules == nil {
		s.data = newData()
	}
	return s, nil
}

// Data returns the live in-memory state. Callers must hold the store
// lock via Update or only read after mutations complete.
func (s *Store) Data() *Data { return s.data }

// Update mutates the state under lock and persists it atomically.
func (s *Store) Update(fn func(*Data) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(s.data); err != nil {
		return err
	}
	return s.saveLocked()
}

// View reads the state under lock.
func (s *Store) View(fn func(*Data)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(s.data)
}

// saveLocked writes the JSON document atomically (tmp file + rename) and
// preserves the destination file's current permission bits.
func (s *Store) saveLocked() error {
	mode := fs.FileMode(0o600)
	if info, err := os.Stat(s.path); err == nil {
		mode = info.Mode().Perm()
	}
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return fmt.Errorf("encode store: %w", err)
	}
	dir := filepath.Dir(s.path)
	tmp, err := os.CreateTemp(dir, ".reviewd-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp store: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return fmt.Errorf("chmod temp store: %w", err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp store: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync temp store: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp store: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("replace store: %w", err)
	}
	return nil
}
