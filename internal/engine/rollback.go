package engine

import (
	"fmt"
	"os"

	"skelgen/internal/plan"
)

// Rollback restores the target directory from its manifest: files that did
// not exist before generation are deleted (including generated-only files),
// replaced files get their exact previous bytes back, and the manifest is
// removed last.
func Rollback(targetDir string) ([]string, error) {
	m, err := LoadManifest(targetDir)
	if err != nil {
		return nil, err
	}
	var undone []string
	for name, entry := range m.Entries {
		full, err := plan.SafeJoin(targetDir, name)
		if err != nil {
			return undone, err
		}
		if !entry.OldExisted {
			if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
				return undone, fmt.Errorf("remove %q: %w", name, err)
			}
			undone = append(undone, "deleted "+name)
			continue
		}
		if err := writeAtomic(full, []byte(entry.OldContent), os.FileMode(entry.Mode)); err != nil {
			return undone, fmt.Errorf("restore %q: %w", name, err)
		}
		undone = append(undone, "restored "+name)
	}
	if err := os.Remove(ManifestPath(targetDir)); err != nil && !os.IsNotExist(err) {
		return undone, fmt.Errorf("remove manifest: %w", err)
	}
	return undone, nil
}
