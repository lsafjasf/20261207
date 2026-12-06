package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Save writes every non-empty collection atomically. It must be called
// with the write lock held (or before the store is published).
func (s *Store) Save(st *State) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	writers := []struct {
		name string
		data any
	}{
		{fileRepos, st.Repositories},
		{fileFragments, st.Fragments},
		{fileLeases, st.Leases},
		{fileRefs, st.References},
		{fileQuestions, st.Questions},
		{fileQueries, st.Queries},
		{fileGaps, st.Gaps},
		{filePermEvents, st.PermissionEvents},
	}
	for _, w := range writers {
		if err := s.writeFile(w.name, w.data); err != nil {
			return err
		}
	}
	return nil
}

// writeFile marshals with indentation, writes a temp file in the same
// directory and renames it into place so readers never see a partial file.
func (s *Store) writeFile(name string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", name, err)
	}
	path := filepath.Join(s.dir, name)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write %s temp: %w", name, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("replace %s: %w", name, err)
	}
	return nil
}

// Paths returns the absolute JSON file paths for audit endpoints.
func (s *Store) Paths() map[string]string {
	return map[string]string{
		"repositories":      filepath.Join(s.dir, fileRepos),
		"fragments":         filepath.Join(s.dir, fileFragments),
		"leases":            filepath.Join(s.dir, fileLeases),
		"cross_repo_refs":   filepath.Join(s.dir, fileRefs),
		"questions":         filepath.Join(s.dir, fileQuestions),
		"query_records":     filepath.Join(s.dir, fileQueries),
		"gaps":              filepath.Join(s.dir, fileGaps),
		"permission_events": filepath.Join(s.dir, filePermEvents),
	}
}
