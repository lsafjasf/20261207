package scene

import "sort"

// OccludedBy returns the IDs of objects that visually cover obj
// (higher z-order with an intersecting box).
func (s *Store) OccludedBy(sceneID, objID string) ([]string, error) {
	sc, err := s.Get(sceneID)
	if err != nil {
		return nil, err
	}
	target, ok := sc.Objects[objID]
	if !ok {
		return nil, ErrNotFound
	}
	var out []string
	for _, other := range sc.Objects {
		if other.ID == target.ID {
			continue
		}
		if other.Z > target.Z && other.Box.Intersects(target.Box) {
			out = append(out, other.ID)
		}
	}
	sort.Strings(out)
	return out, nil
}

// HoverHit describes what sits under the cursor at a point.
type HoverHit struct {
	Point      BBox     `json:"-"`
	X          int      `json:"x"`
	Y          int      `json:"y"`
	Top        *Object  `json:"top,omitempty"`
	Under      []Object `json:"under,omitempty"`
	OccludedBy []string `json:"occluded_by,omitempty"`
}

// Hover returns the topmost object at (x, y) plus every object under
// the point, so a UI can localize answers on hover.
func (s *Store) Hover(sceneID string, x, y int) (*HoverHit, error) {
	sc, err := s.Get(sceneID)
	if err != nil {
		return nil, err
	}
	hit := &HoverHit{X: x, Y: y}
	for _, obj := range sc.Objects {
		if obj.Box.Contains(x, y) {
			hit.Under = append(hit.Under, *obj)
		}
	}
	sort.Slice(hit.Under, func(i, j int) bool { return hit.Under[i].Z > hit.Under[j].Z })
	if len(hit.Under) > 0 {
		top := hit.Under[0]
		hit.Top = &top
		for _, o := range hit.Under[1:] {
			hit.OccludedBy = append(hit.OccludedBy, o.ID)
		}
	}
	return hit, nil
}
