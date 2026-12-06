package review

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

var ErrNotFound = errors.New("review resource not found")
var ErrInvalid = errors.New("invalid review request")
var ErrLease = errors.New("resource lease unavailable")

type Store struct {
	Path string
}

func NewStore(path string) *Store {
	return &Store{Path: path}
}

func NewSnapshot() *Snapshot {
	now := timeNow()
	return &Snapshot{
		SchemaVersion:   SchemaVersion,
		GeneratedAt:     now,
		Comments:        []*Comment{},
		Executions:      []ExecutionResult{},
		Revisions:       []Revision{},
		Leases:          []Lease{},
		SubmissionIDs:   []string{},
		StaleReferences: []StaleReference{},
	}
}

func (s *Store) Load() (*Snapshot, error) {
	data, err := os.ReadFile(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return NewSnapshot(), nil
	}
	if err != nil {
		return nil, fmt.Errorf("read review snapshot %s: %w", s.Path, err)
	}
	snapshot := NewSnapshot()
	if err := json.Unmarshal(data, snapshot); err != nil {
		return nil, fmt.Errorf("parse review snapshot %s: %w", s.Path, err)
	}
	if snapshot.SchemaVersion == "" {
		snapshot.SchemaVersion = SchemaVersion
	}
	if snapshot.Comments == nil {
		snapshot.Comments = []*Comment{}
	}
	if snapshot.Executions == nil {
		snapshot.Executions = []ExecutionResult{}
	}
	if snapshot.Revisions == nil {
		snapshot.Revisions = []Revision{}
	}
	if snapshot.Leases == nil {
		snapshot.Leases = []Lease{}
	}
	if snapshot.SubmissionIDs == nil {
		snapshot.SubmissionIDs = []string{}
	}
	if snapshot.StaleReferences == nil {
		snapshot.StaleReferences = []StaleReference{}
	}
	for _, comment := range snapshot.Comments {
		if comment.Sources == nil {
			comment.Sources = []SourceRef{}
		}
		if comment.Conversation == nil {
			comment.Conversation = []Turn{}
		}
		if comment.AnchorHistory == nil {
			comment.AnchorHistory = []AnchorHistory{}
		}
		if comment.Actions == nil {
			comment.Actions = []ActionRecord{}
		}
	}
	return snapshot, nil
}

// Save writes a temp file in the same directory, fsyncs it, and renames it
// into place. The replacement is mode 0600 so review chains and lease tokens
// are not world-readable.
func (s *Store) Save(snapshot *Snapshot) error {
	if s.Path == "" {
		return fmt.Errorf("snapshot path is empty")
	}
	dir := filepath.Dir(s.Path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create snapshot directory: %w", err)
	}
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal snapshot: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".reviewdedupe-*.json.tmp")
	if err != nil {
		return fmt.Errorf("create temporary snapshot: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("chmod temporary snapshot: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temporary snapshot: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync temporary snapshot: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary snapshot: %w", err)
	}
	if err := os.Rename(tmpName, s.Path); err != nil {
		return fmt.Errorf("replace snapshot: %w", err)
	}
	return nil
}

func WriteJSONFile(path string, value any) error {
	if path == "" {
		return fmt.Errorf("output path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}
