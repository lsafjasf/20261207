// Package imagestore persists the encoded bytes of every image version on
// disk, keyed by logical image ID and version number.
package imagestore

import (
	"fmt"
	"os"
	"path/filepath"

	"imagerebind/internal/imaging"
)

// Store keeps versioned image bytes under a root directory.
type Store struct {
	root string
}

// New opens a store rooted at root, creating it on demand.
func New(root string) (*Store, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	return &Store{root: root}, nil
}

// Save writes one version and returns its file path.
func (s *Store) Save(imageID string, version int, format string, raw []byte) (string, error) {
	dir := filepath.Join(s.root, imageID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, fmt.Sprintf("v%d.%s", version, ext(format)))
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// Load decodes a previously saved version.
func (s *Store) Load(imageID string, version int) (*imaging.DecodedImage, error) {
	matches, err := filepath.Glob(filepath.Join(s.root, imageID, fmt.Sprintf("v%d.*", version)))
	if err != nil {
		return nil, err
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("image bytes not found for %s version %d", imageID, version)
	}
	raw, err := os.ReadFile(matches[0])
	if err != nil {
		return nil, err
	}
	return imaging.Decode(raw)
}

func ext(format string) string {
	switch format {
	case "jpeg", "jpg":
		return "jpg"
	case "png":
		return "png"
	default:
		return "bin"
	}
}
