package interest

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const journalFileName = "consent-journal.json"

// FileStore persists the whole consent journal as one JSON document.
// Writes go through a temp file plus rename so a crash never leaves a
// truncated journal.
type FileStore struct {
	path string
}

func NewFileStore(dir string) (*FileStore, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	clean := filepath.Clean(dir)
	return &FileStore{path: filepath.Join(clean, journalFileName)}, nil
}

// Path reports the absolute journal location for documentation/audits.
func (f *FileStore) Path() string { return f.path }

// Load reads the journal. A missing file means a fresh, empty service.
func (f *FileStore) Load() (*ConsentJournal, error) {
	data, err := os.ReadFile(f.path)
	if errors.Is(err, os.ErrNotExist) {
		return newJournal(), nil
	}
	if err != nil {
		return nil, fmt.Errorf("read journal: %w", err)
	}
	j := newJournal()
	if err := json.Unmarshal(data, j); err != nil {
		return nil, fmt.Errorf("decode journal: %w", err)
	}
	if j.Items == nil {
		j.Items = map[string]*Item{}
	}
	if j.Leases == nil {
		j.Leases = map[string]*Lease{}
	}
	return j, nil
}

// Save atomically replaces the journal file.
func (f *FileStore) Save(j *ConsentJournal) error {
	data, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return fmt.Errorf("encode journal: %w", err)
	}
	tmp := f.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write journal temp: %w", err)
	}
	if err := os.Rename(tmp, f.path); err != nil {
		return fmt.Errorf("replace journal: %w", err)
	}
	return nil
}

func newJournal() *ConsentJournal {
	return &ConsentJournal{
		Items:     map[string]*Item{},
		Leases:    map[string]*Lease{},
		Snapshots: []AuthorizationSnapshot{},
		Usage:     []UsageRecord{},
	}
}
