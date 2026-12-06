// Package scene provides a local mock visual scene engine with
// occluding and multi-instance objects. Every mutation of an object
// bumps its version so that previously issued regions go stale.
package scene

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

// BBox is an axis-aligned rectangle in pixel coordinates.
type BBox struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// Contains reports whether point (px, py) lies inside the box.
func (b BBox) Contains(px, py int) bool {
	return px >= b.X && px < b.X+b.W && py >= b.Y && py < b.Y+b.H
}

// Intersects reports whether two boxes overlap.
func (b BBox) Intersects(o BBox) bool {
	return b.X < o.X+o.W && o.X < b.X+b.W && b.Y < o.Y+o.H && o.Y < b.Y+b.H
}

// Object is a mock visual entity. Version increments on every move;
// any region minted against an older version is invalid evidence.
type Object struct {
	ID        string    `json:"id"`
	Label     string    `json:"label"`
	Color     string    `json:"color"`
	Box       BBox      `json:"box"`
	Z         int       `json:"z"`
	Version   int       `json:"version"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Scene is a flat collection of objects.
type Scene struct {
	ID      string             `json:"id"`
	Name    string             `json:"name"`
	Objects map[string]*Object `json:"objects"`
}

// MoveCallback fires after an object moved (and its version bumped).
type MoveCallback func(sceneID string, obj Object)

// Store holds mock scenes and notifies listeners about moves.
type Store struct {
	mu     sync.RWMutex
	scenes map[string]*Scene
	onMove []MoveCallback
}

// ErrNotFound is returned for unknown scenes or objects.
var ErrNotFound = errors.New("not found")

// NewStore builds a store seeded with the mock scenes.
func NewStore() *Store {
	s := &Store{scenes: map[string]*Scene{}}
	for _, sc := range mockScenes() {
		s.scenes[sc.ID] = sc
	}
	return s
}

// OnMove registers a callback invoked after every object move.
func (s *Store) OnMove(cb MoveCallback) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onMove = append(s.onMove, cb)
}

// List returns scene summaries.
func (s *Store) List() []*Scene {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Scene, 0, len(s.scenes))
	for _, sc := range s.scenes {
		out = append(out, sc)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Get returns a deep copy of a scene.
func (s *Store) Get(id string) (*Scene, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sc, ok := s.scenes[id]
	if !ok {
		return nil, fmt.Errorf("scene %q: %w", id, ErrNotFound)
	}
	cp := &Scene{ID: sc.ID, Name: sc.Name, Objects: map[string]*Object{}}
	for k, v := range sc.Objects {
		obj := *v
		cp.Objects[k] = &obj
	}
	return cp, nil
}

// Object returns a copy of one object.
func (s *Store) Object(sceneID, objID string) (Object, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sc, ok := s.scenes[sceneID]
	if !ok {
		return Object{}, fmt.Errorf("scene %q: %w", sceneID, ErrNotFound)
	}
	obj, ok := sc.Objects[objID]
	if !ok {
		return Object{}, fmt.Errorf("object %q: %w", objID, ErrNotFound)
	}
	return *obj, nil
}

// MoveObject relocates an object, bumps its version and notifies
// listeners so dependent regions can be invalidated.
func (s *Store) MoveObject(sceneID, objID string, x, y int) (Object, error) {
	s.mu.Lock()
	sc, ok := s.scenes[sceneID]
	if !ok {
		s.mu.Unlock()
		return Object{}, fmt.Errorf("scene %q: %w", sceneID, ErrNotFound)
	}
	obj, ok := sc.Objects[objID]
	if !ok {
		s.mu.Unlock()
		return Object{}, fmt.Errorf("object %q: %w", objID, ErrNotFound)
	}
	obj.Box.X = x
	obj.Box.Y = y
	obj.Version++
	obj.UpdatedAt = time.Now().UTC()
	moved := *obj
	callbacks := append([]MoveCallback(nil), s.onMove...)
	s.mu.Unlock()
	for _, cb := range callbacks {
		cb(sceneID, moved)
	}
	return moved, nil
}
