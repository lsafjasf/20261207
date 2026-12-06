// Package engine applies generated plans transactionally and keeps a JSON
// manifest with generation provenance and rollback information.
package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// ManifestName is the on-disk manifest relative to the target directory.
const ManifestName = ".skelgen-manifest.json"

// Entry records one generated file, including the previous content so a
// rollback can restore old values and delete newly created files.
type Entry struct {
	Name        string `json:"name"`
	Action      string `json:"action"`
	NewSHA256   string `json:"new_sha256"`
	OldSHA256   string `json:"old_sha256,omitempty"`
	OldContent  string `json:"old_content,omitempty"`
	OldExisted  bool   `json:"old_existed"`
	Mode        uint32 `json:"mode"`
	TemplateRev string `json:"template_rev"`
	RunNo       int64  `json:"run_no"`
}

// Manifest is the JSON record persisted after a successful generation.
type Manifest struct {
	Version   int              `json:"version"`
	RunID     string           `json:"run_id"`
	CreatedAt string           `json:"created_at"`
	Source    Source           `json:"source"`
	GoVersion string           `json:"go_version"`
	Module    string           `json:"module"`
	StatusRun int64            `json:"status_run_no"`
	RunCheck  string           `json:"run_check"`
	Entries   map[string]Entry `json:"entries"`
}

// Source captures the provenance of the generated files.
type Source struct {
	MockBaseURL string `json:"mock_base_url"`
	Revision    string `json:"revision"`
}

// ManifestPath returns the manifest location inside targetDir.
func ManifestPath(targetDir string) string {
	return filepath.Join(targetDir, ManifestName)
}

// LoadManifest reads and decodes the manifest; a missing file is an error.
func LoadManifest(targetDir string) (*Manifest, error) {
	raw, err := os.ReadFile(ManifestPath(targetDir))
	if err != nil {
		return nil, fmt.Errorf("load manifest: %w", err)
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("decode manifest: %w", err)
	}
	if m.Entries == nil {
		m.Entries = map[string]Entry{}
	}
	return &m, nil
}

// BaselineHashes returns old-content hashes keyed by target file name.
func (m *Manifest) BaselineHashes() map[string]string {
	out := make(map[string]string, len(m.Entries))
	for name, entry := range m.Entries {
		if entry.OldExisted && entry.OldSHA256 != "" {
			out[name] = entry.OldSHA256
		}
	}
	return out
}

// writeAtomic writes data through a temp file and renames it into place.
func writeAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".skelgen-write-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
