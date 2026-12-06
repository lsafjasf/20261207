package registry

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// ErrNotFound is returned when an image, version or region is missing.
var ErrNotFound = errors.New("registry entry not found")

// Store is the JSON-backed registry. All mutations are serialized by a mutex
// and immediately persisted so a crash never loses a rebinding trace.
type Store struct {
	mu       sync.RWMutex
	path     string
	failPath string
	images   map[string]*Image
}

// NewStore opens (or creates) the registry at path.
func NewStore(path string) (*Store, error) {
	s := &Store{
		path:     path,
		failPath: filepath.Join(filepath.Dir(path), "failures.jsonl"),
		images:   map[string]*Image{},
	}
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		var file StoreFile
		if err := json.Unmarshal(raw, &file); err != nil {
			return nil, fmt.Errorf("parse registry %s: %w", path, err)
		}
		if file.Images != nil {
			s.images = file.Images
		}
	case errors.Is(err, os.ErrNotExist):
	default:
		return nil, err
	}
	return s, nil
}

// Persist writes the registry atomically via a temp file plus rename.
func (s *Store) Persist() error {
	s.mu.RLock()
	file := StoreFile{Images: s.images}
	s.mu.RUnlock()
	raw, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// CreateImage registers a logical image with its first version.
func (s *Store) CreateImage(id string, v Version) (*Image, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.images[id]; exists {
		return nil, fmt.Errorf("image %q already exists", id)
	}
	if v.Number == 0 {
		v.Number = 1
	}
	v.CreatedAt = time.Now().UTC()
	img := &Image{
		ID:       id,
		Versions: map[int]*Version{v.Number: &v},
		Regions:  map[string]*Region{},
		NextVer:  v.Number + 1,
	}
	s.images[id] = img
	return img, nil
}

// AddVersion stores a new version derived from an existing one.
func (s *Store) AddVersion(id string, v Version) (*Version, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	img, ok := s.images[id]
	if !ok {
		return nil, fmt.Errorf("%w: image %s", ErrNotFound, id)
	}
	if v.Number == 0 {
		v.Number = img.NextVer
	}
	if _, clash := img.Versions[v.Number]; clash {
		return nil, fmt.Errorf("version %d already exists for %s", v.Number, id)
	}
	v.CreatedAt = time.Now().UTC()
	img.Versions[v.Number] = &v
	img.NextVer = v.Number + 1
	return img.Versions[v.Number], nil
}

// GetImage returns a deep copy so callers cannot mutate stored state.
func (s *Store) GetImage(id string) (*Image, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	img, ok := s.images[id]
	if !ok {
		return nil, fmt.Errorf("%w: image %s", ErrNotFound, id)
	}
	return cloneImage(img), nil
}

// ListImages returns stored image IDs in lexicographic order.
func (s *Store) ListImages() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := make([]string, 0, len(s.images))
	for id := range s.images {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
