package prefservice

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ArchiveFile is the on-disk JSON document retaining conflicts and
// superseded preferences with their run number and version.
type ArchiveFile struct {
	Run                 int64                `json:"run"`
	Version             int64                `json:"version"`
	Conflicts           []Conflict           `json:"conflicts"`
	ArchivedPreferences []ArchivedPreference `json:"archivedPreferences"`
}

// Archive persists conflict records and archived preferences to JSON.
type Archive struct {
	path string
}

// NewArchive opens an archive rooted at the given file path.
func NewArchive(path string) *Archive {
	return &Archive{path: path}
}

// Load reads the archive document. A missing file yields an empty
// document rather than an error.
func (a *Archive) Load() (ArchiveFile, error) {
	data, err := os.ReadFile(a.path)
	if errors.Is(err, os.ErrNotExist) {
		return ArchiveFile{}, nil
	}
	if err != nil {
		return ArchiveFile{}, err
	}
	var doc ArchiveFile
	if err := json.Unmarshal(data, &doc); err != nil {
		return ArchiveFile{}, fmt.Errorf("parse archive %s: %w", a.path, err)
	}
	return doc, nil
}

// Save writes the document atomically via a sibling temp file.
func (a *Archive) Save(doc ArchiveFile) error {
	if err := os.MkdirAll(filepath.Dir(a.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(a.path), ".archive-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, a.path)
}
