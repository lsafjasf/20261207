// Package store persists service state as JSON files using only the standard
// library. Writes are atomic (temp file + rename) and the engine serializes
// callers, so no partial JSON is ever visible.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"ocrfix/internal/domain"
)

// Store reads and writes the JSON archive on disk.
type Store struct {
	root string
}

// New creates the data layout under root.
func New(root string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(root, "documents"), 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "archive"), 0o755); err != nil {
		return nil, fmt.Errorf("create archive dir: %w", err)
	}
	return &Store{root: root}, nil
}

// Root exposes the data directory.
func (s *Store) Root() string { return s.root }

func (s *Store) docPath(id string) string {
	return filepath.Join(s.root, "documents", id+".json")
}

// SaveDocument writes one document (fragments and derived items included).
func (s *Store) SaveDocument(doc *domain.Document, derived []*domain.Derived) error {
	payload := struct {
		Document *domain.Document  `json:"document"`
		Derived  []*domain.Derived `json:"derived"`
	}{Document: doc, Derived: derived}
	return writeJSON(s.docPath(doc.ID), payload)
}

// LoadDocument reads one document envelope.
func (s *Store) LoadDocument(id string) (*domain.Document, []*domain.Derived, error) {
	raw, err := os.ReadFile(s.docPath(id))
	if err != nil {
		return nil, nil, err
	}
	var payload struct {
		Document *domain.Document  `json:"document"`
		Derived  []*domain.Derived `json:"derived"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, nil, fmt.Errorf("decode document %s: %w", id, err)
	}
	if payload.Document.Fragments == nil {
		payload.Document.Fragments = map[string]*domain.Fragment{}
	}
	return payload.Document, payload.Derived, nil
}

// ListDocuments returns the stored document IDs in lexical order.
func (s *Store) ListDocuments() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(s.root, "documents"))
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		ids = append(ids, entry.Name()[:len(entry.Name())-len(".json")])
	}
	return ids, nil
}

// SaveHistory writes the deduplicated correction-history archive.
func (s *Store) SaveHistory(records []domain.HistoryRecord) error {
	return writeJSON(filepath.Join(s.root, "archive", "correction_history.json"),
		domain.HistoryFile{Records: records})
}

// LoadHistory reads the correction-history archive.
func (s *Store) LoadHistory() ([]domain.HistoryRecord, error) {
	var payload domain.HistoryFile
	if err := readJSON(filepath.Join(s.root, "archive", "correction_history.json"), &payload); err != nil {
		return nil, err
	}
	return payload.Records, nil
}

// SaveRetries writes the deduplicated failed-retry archive.
func (s *Store) SaveRetries(records []domain.RetryRecord) error {
	return writeJSON(filepath.Join(s.root, "archive", "failed_retries.json"),
		domain.RetriesFile{Records: records})
}

// LoadRetries reads the failed-retry archive.
func (s *Store) LoadRetries() ([]domain.RetryRecord, error) {
	var payload domain.RetriesFile
	if err := readJSON(filepath.Join(s.root, "archive", "failed_retries.json"), &payload); err != nil {
		return nil, err
	}
	return payload.Records, nil
}

// SaveLocks writes the locked-value archive.
func (s *Store) SaveLocks(locks map[string]domain.Lock) error {
	return writeJSON(filepath.Join(s.root, "archive", "locks.json"),
		domain.LocksFile{Locks: locks})
}

// LoadLocks reads the locked-value archive.
func (s *Store) LoadLocks() (map[string]domain.Lock, error) {
	var payload domain.LocksFile
	if err := readJSON(filepath.Join(s.root, "archive", "locks.json"), &payload); err != nil {
		return nil, err
	}
	if payload.Locks == nil {
		payload.Locks = map[string]domain.Lock{}
	}
	return payload.Locks, nil
}

// IsNotExist reports whether an error means the file is absent.
func IsNotExist(err error) bool { return errors.Is(err, fs.ErrNotExist) }

func readJSON(path string, dest any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, dest); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return nil
}

func writeJSON(path string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
