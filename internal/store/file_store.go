// Package store persists review state and the append-only archive as JSON
// files. Both files are replaced with a same-directory temporary file followed
// by an atomic rename.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"memoryreview/internal/domain"
)

const (
	stateFile   = "state.json"
	archiveFile = "archive.json"
)

// FileStore binds review state to a data directory.
type FileStore struct {
	dir         string
	statePath   string
	archivePath string
}

// New constructs a file-backed store rooted at dir.
func New(dir string) *FileStore {
	return &FileStore{
		dir:         dir,
		statePath:   filepath.Join(dir, stateFile),
		archivePath: filepath.Join(dir, archiveFile),
	}
}

// Paths returns the state and archive file locations.
func (s *FileStore) Paths() (string, string) {
	return s.statePath, s.archivePath
}

// Load restores state and archive records. Missing files produce a fresh
// state. A corrupt or unsupported state file is an error, never a silent reset.
func (s *FileStore) Load() (*domain.State, []domain.ArchiveRecord, error) {
	state := domain.NewState()
	raw, err := os.ReadFile(s.statePath)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, nil, fmt.Errorf("read review state: %w", err)
	default:
		if err := json.Unmarshal(raw, state); err != nil {
			return nil, nil, fmt.Errorf("decode review state: %w", err)
		}
	}
	if state.SchemaVersion != domain.SchemaVersion {
		return nil, nil, fmt.Errorf("unsupported review state schema %d", state.SchemaVersion)
	}
	normalizeState(state)

	var archives []domain.ArchiveRecord
	raw, err = os.ReadFile(s.archivePath)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, nil, fmt.Errorf("read review archive: %w", err)
	default:
		if err := json.Unmarshal(raw, &archives); err != nil {
			return nil, nil, fmt.Errorf("decode review archive: %w", err)
		}
	}
	return state, archives, nil
}

// Save writes state and archive as pretty-printed JSON. Both temporary files
// are prepared before either rename so encoding failures cannot replace a good
// snapshot with a partial one.
func (s *FileStore) Save(state *domain.State, archives []domain.ArchiveRecord) error {
	if state == nil {
		return fmt.Errorf("review state is nil")
	}
	if state.SchemaVersion != domain.SchemaVersion {
		return fmt.Errorf("unsupported review state schema %d", state.SchemaVersion)
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	normalizeState(state)

	stateRaw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode review state: %w", err)
	}
	archiveRaw, err := json.MarshalIndent(archives, "", "  ")
	if err != nil {
		return fmt.Errorf("encode review archive: %w", err)
	}
	stateTmp, err := writeTemp(s.statePath, stateRaw)
	if err != nil {
		return err
	}
	archiveTmp, err := writeTemp(s.archivePath, archiveRaw)
	if err != nil {
		_ = os.Remove(stateTmp)
		return err
	}
	if err := os.Rename(archiveTmp, s.archivePath); err != nil {
		_ = os.Remove(stateTmp)
		_ = os.Remove(archiveTmp)
		return fmt.Errorf("replace review archive: %w", err)
	}
	if err := os.Rename(stateTmp, s.statePath); err != nil {
		_ = os.Remove(stateTmp)
		return fmt.Errorf("replace review state: %w", err)
	}
	return nil
}

func writeTemp(destination string, raw []byte) (string, error) {
	file, err := os.CreateTemp(filepath.Dir(destination), filepath.Base(destination)+".tmp-*")
	if err != nil {
		return "", fmt.Errorf("create temporary file: %w", err)
	}
	name := file.Name()
	if _, err := file.Write(raw); err != nil {
		_ = file.Close()
		_ = os.Remove(name)
		return "", fmt.Errorf("write temporary file: %w", err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		_ = os.Remove(name)
		return "", fmt.Errorf("sync temporary file: %w", err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(name)
		return "", fmt.Errorf("close temporary file: %w", err)
	}
	return name, nil
}

func normalizeState(state *domain.State) {
	if state.Candidates == nil {
		state.Candidates = map[string]*domain.Candidate{}
	}
	if state.Memories == nil {
		state.Memories = map[string]*domain.Memory{}
	}
	if state.Reviews == nil {
		state.Reviews = map[string]*domain.ReviewRecord{}
	}
	if state.Quarantines == nil {
		state.Quarantines = map[string]*domain.Quarantine{}
	}
	if state.Events == nil {
		state.Events = []domain.Event{}
	}
	if state.NextSequence == 0 {
		state.NextSequence = 1
	}
}
