package scene

import "time"

// mockScenes seeds two scenes: one with occlusion, one with multiple
// same-color instances plus a similar-color distractor. The distractor
// exists to prove that stale evidence is never re-anchored by color.
func mockScenes() []*Scene {
	now := time.Now().UTC()
	obj := func(id, label, color string, x, y, w, h, z int) *Object {
		return &Object{
			ID: id, Label: label, Color: color,
			Box: BBox{X: x, Y: y, W: w, H: h},
			Z:   z, Version: 1, UpdatedAt: now,
		}
	}
	street := &Scene{ID: "street", Name: "街道（遮挡场景）", Objects: map[string]*Object{}}
	for _, o := range []*Object{
		obj("car-1", "car", "red", 10, 10, 40, 20, 1),
		obj("car-2", "car", "red", 100, 10, 40, 20, 1),
		obj("person-1", "person", "blue", 25, 15, 10, 25, 0), // occluded by car-1
		obj("sign-1", "sign", "yellow", 70, 5, 10, 10, 1),
	} {
		street.Objects[o.ID] = o
	}
	desk := &Scene{ID: "desk", Name: "桌面（多实例场景）", Objects: map[string]*Object{}}
	for _, o := range []*Object{
		obj("cup-1", "cup", "red", 5, 5, 8, 8, 1),
		obj("cup-2", "cup", "red", 50, 5, 8, 8, 1),
		obj("book-1", "book", "red", 20, 20, 15, 10, 1),      // same color, different object
		obj("laptop-1", "laptop", "gray", 22, 18, 20, 14, 2), // occludes book-1
	} {
		desk.Objects[o.ID] = o
	}
	return []*Scene{street, desk}
}
