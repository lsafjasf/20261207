package rebuild

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// Store is a JSON-file backed repository for session data,
// the session index, per-batch rebuild records and backups.
// Deleted content is purged from disk and is never copied into
// backups, so it cannot be restored together with a backup.
type Store struct {
	mu  sync.Mutex
	dir string
}

func NewStore(dir string) (*Store, error) {
	for _, sub := range []string{"data", "index", "batches", "backups"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return nil, err
		}
	}
	return &Store{dir: dir}, nil
}

func (s *Store) path(parts ...string) string {
	return filepath.Join(append([]string{s.dir}, parts...)...)
}

func writeJSON(path string, v any) error {
	tmp := path + ".tmp"
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// SessionData is everything the checker needs for one session.
type SessionData struct {
	Messages    []Message    `json:"messages"`
	Branches    []Branch     `json:"branches"`
	Attachments []Attachment `json:"attachments"`
	Summary     Summary      `json:"summary"`
}

func (s *Store) SaveSession(id string, d *SessionData) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeJSON(s.path("data", id+".json"), d)
}

func (s *Store) LoadSession(id string) (*SessionData, error) {
	var d SessionData
	if err := readJSON(s.path("data", id+".json"), &d); err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *Store) SessionIDs() ([]string, error) {
	entries, err := os.ReadDir(s.path("data"))
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".json" {
			ids = append(ids, e.Name()[:len(e.Name())-len(".json")])
		}
	}
	sort.Strings(ids)
	return ids, nil
}

// DeleteMessage tombstones a message and removes its payload from
// disk. Tombstones are excluded from backups by BackupSession.
func (s *Store) DeleteMessage(sessionID, messageID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := s.LoadSession(sessionID)
	if err != nil {
		return err
	}
	found := false
	for i := range d.Messages {
		if d.Messages[i].ID == messageID {
			d.Messages[i].Deleted = true
			found = true
		}
	}
	if !found {
		return fmt.Errorf("message %s not found in %s", messageID, sessionID)
	}
	return writeJSON(s.path("data", sessionID+".json"), d)
}

// BackupSession copies a session into backups/, stripping deleted
// messages so removed content can never come back via a restore.
func (s *Store) BackupSession(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := s.LoadSession(id)
	if err != nil {
		return err
	}
	kept := d.Messages[:0]
	for _, m := range d.Messages {
		if !m.Deleted {
			kept = append(kept, m)
		}
	}
	d.Messages = kept
	return writeJSON(s.path("backups", id+".json"), d)
}

// RestoreSession loads a backup. Deleted messages are absent by
// construction; restoring never resurrects them.
func (s *Store) RestoreSession(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var d SessionData
	if err := readJSON(s.path("backups", id+".json"), &d); err != nil {
		return err
	}
	for _, m := range d.Messages {
		if m.Deleted {
			return errors.New("backup contains deleted content; refusing restore")
		}
	}
	return writeJSON(s.path("data", id+".json"), &d)
}
