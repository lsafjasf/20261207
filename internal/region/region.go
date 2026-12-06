// Package region mints evidence regions bound to an object version
// and a timestamp, and invalidates them when the object moves.
package region

import (
	"fmt"
	"sync"
	"time"

	"vqasvc/internal/scene"
)

// Region pins an answer to exactly one object version at one moment.
type Region struct {
	ID            string     `json:"id"`
	SceneID       string     `json:"scene_id"`
	ObjectID      string     `json:"object_id"`
	ObjectVersion int        `json:"object_version"`
	Box           scene.BBox `json:"box"`
	CreatedAt     time.Time  `json:"created_at"`
	Invalid       bool       `json:"invalid"`
	InvalidatedAt *time.Time `json:"invalidated_at,omitempty"`
	InvalidReason string     `json:"invalid_reason,omitempty"`
}

// Registry issues and invalidates regions.
type Registry struct {
	mu      sync.RWMutex
	seq     int
	regions map[string]*Region
}

// NewRegistry creates an empty registry.
func NewRegistry() *Registry {
	return &Registry{regions: map[string]*Region{}}
}

// Mint creates a region for the object's current version.
func (r *Registry) Mint(sceneID string, obj scene.Object) Region {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seq++
	reg := &Region{
		ID:            fmt.Sprintf("reg-%d", r.seq),
		SceneID:       sceneID,
		ObjectID:      obj.ID,
		ObjectVersion: obj.Version,
		Box:           obj.Box,
		CreatedAt:     time.Now().UTC(),
	}
	r.regions[reg.ID] = reg
	return *reg
}

// Get returns a region by ID.
func (r *Registry) Get(id string) (Region, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	reg, ok := r.regions[id]
	if !ok {
		return Region{}, false
	}
	return *reg, true
}

// InvalidateObject marks every still-valid region of the object as
// invalid and returns them, so dependent answers can be regenerated.
func (r *Registry) InvalidateObject(sceneID, objID, reason string) []Region {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UTC()
	var out []Region
	for _, reg := range r.regions {
		if reg.SceneID == sceneID && reg.ObjectID == objID && !reg.Invalid {
			reg.Invalid = true
			reg.InvalidatedAt = &now
			reg.InvalidReason = reason
			out = append(out, *reg)
		}
	}
	return out
}

// List returns all regions, valid and invalid.
func (r *Registry) List() []Region {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Region, 0, len(r.regions))
	for _, reg := range r.regions {
		out = append(out, *reg)
	}
	return out
}
