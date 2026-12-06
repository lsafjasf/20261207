// Package archive appends audit records (human rejections, stale
// region references) to JSON files on disk.
package archive

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// File names used under the archive directory.
const (
	RejectionsFile = "rejections.json"
	StaleRefsFile  = "stale_refs.json"
)

// RejectionRecord archives a human rejection of an answer.
type RejectionRecord struct {
	TaskID   string    `json:"task_id"`
	AnswerID string    `json:"answer_id"`
	RegionID string    `json:"region_id,omitempty"`
	Reviewer string    `json:"reviewer"`
	Reason   string    `json:"reason"`
	Caller   string    `json:"caller"`
	At       time.Time `json:"at"`
}

// StaleRefRecord archives a reference to a region that went invalid,
// e.g. after the underlying object moved.
type StaleRefRecord struct {
	TaskID     string    `json:"task_id"`
	AnswerID   string    `json:"answer_id"`
	RegionID   string    `json:"region_id"`
	ObjectID   string    `json:"object_id"`
	OldVersion int       `json:"old_version"`
	NewVersion int       `json:"new_version"`
	Reason     string    `json:"reason"`
	Caller     string    `json:"caller"`
	At         time.Time `json:"at"`
}

// Archive appends records to JSON array files.
type Archive struct {
	mu  sync.Mutex
	dir string
}

// New creates an archive rooted at dir, creating it if needed.
func New(dir string) (*Archive, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Archive{dir: dir}, nil
}

// Append adds one record to the named JSON file.
func (a *Archive) Append(name string, rec any) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	path := filepath.Join(a.dir, name)
	var records []json.RawMessage
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &records); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	records = append(records, raw)
	out, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, out, 0o644)
}

// Read returns the raw records of the named JSON file.
func (a *Archive) Read(name string) ([]json.RawMessage, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	data, err := os.ReadFile(filepath.Join(a.dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var records []json.RawMessage
	if err := json.Unmarshal(data, &records); err != nil {
		return nil, err
	}
	return records, nil
}
