package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

type Store struct {
	dir  string
	mu   sync.Mutex
	data State
}

func OpenStore(dir string) (*Store, error) {
	if dir == "" {
		return nil, errors.New("data directory is required")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	s := &Store{dir: dir}
	raw, err := os.ReadFile(filepath.Join(dir, "state.json"))
	switch {
	case errors.Is(err, os.ErrNotExist):
		s.data = State{}
	case err != nil:
		return nil, fmt.Errorf("read state.json: %w", err)
	default:
		if err := json.Unmarshal(raw, &s.data); err != nil {
			return nil, fmt.Errorf("parse state.json: %w", err)
		}
	}
	return s, nil
}

func (s *Store) Dir() string { return s.dir }

func (s *Store) Data() *State { return &s.data }

func (s *Store) NextID(prefix string) string {
	s.data.Sequence++
	return fmt.Sprintf("%s-%06d", prefix, s.data.Sequence)
}

func writeJSONAtomic(path string, value any, mode os.FileMode) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func (s *Store) Persist() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := writeJSONAtomic(filepath.Join(s.dir, "state.json"), s.data, 0o600); err != nil {
		return fmt.Errorf("write state.json: %w", err)
	}
	if err := writeJSONAtomic(filepath.Join(s.dir, "failures.json"), s.data.Failures, 0o600); err != nil {
		return fmt.Errorf("write failures.json: %w", err)
	}
	if err := writeJSONAtomic(filepath.Join(s.dir, "audit.json"), s.data.Audit, 0o600); err != nil {
		return fmt.Errorf("write audit.json: %w", err)
	}
	return nil
}

func (s *Store) WriteSnapshotFile(file SnapshotFile) (SnapshotRecord, error) {
	raw, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return SnapshotRecord{}, err
	}
	sum := sha256.Sum256(raw)
	relPath := filepath.ToSlash(filepath.Join("snapshots", fmt.Sprintf("%s-%s.json", file.Kind, file.SnapshotID)))
	absPath := filepath.Join(s.dir, filepath.FromSlash(relPath))
	if err := writeJSONAtomic(absPath, file, 0o600); err != nil {
		return SnapshotRecord{}, err
	}
	return SnapshotRecord{
		ID:        file.SnapshotID,
		Kind:      file.Kind,
		Path:      relPath,
		At:        file.CreatedAt,
		ActorID:   file.Principal.UserID,
		Role:      file.Principal.Role,
		ProjectID: scopeString(file.Scope, "projectId"),
		Purpose:   scopeString(file.Scope, "purpose"),
		Redacted:  file.Redacted,
		ItemCount: len(file.Items),
		SHA256:    hex.EncodeToString(sum[:]),
	}, nil
}

func scopeString(scope map[string]any, key string) string {
	if scope == nil {
		return ""
	}
	value, ok := scope[key].(string)
	if !ok {
		return ""
	}
	return value
}

func (s *Store) ReadSnapshot(record SnapshotRecord) (SnapshotFile, error) {
	var file SnapshotFile
	raw, err := os.ReadFile(filepath.Join(s.dir, filepath.FromSlash(record.Path)))
	if err != nil {
		return SnapshotFile{}, err
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return SnapshotFile{}, err
	}
	return file, nil
}
