package scene_test

import (
	"testing"

	"vqasvc/internal/scene"
)

func TestHoverOcclusion(t *testing.T) {
	s := scene.NewStore()
	// Point (27, 20) lies inside both car-1 (z=1) and person-1 (z=0).
	hit, err := s.Hover("street", 27, 20)
	if err != nil {
		t.Fatal(err)
	}
	if hit.Top == nil || hit.Top.ID != "car-1" {
		t.Fatalf("expected topmost car-1, got %+v", hit.Top)
	}
	if len(hit.Under) != 2 {
		t.Fatalf("expected 2 objects under point, got %+v", hit.Under)
	}
	occ, err := s.OccludedBy("street", "person-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(occ) != 1 || occ[0] != "car-1" {
		t.Fatalf("person-1 should be occluded by car-1, got %v", occ)
	}
}

func TestMoveBumpsVersion(t *testing.T) {
	s := scene.NewStore()
	moved, err := s.MoveObject("desk", "cup-1", 40, 40)
	if err != nil {
		t.Fatal(err)
	}
	if moved.Version != 2 || moved.Box.X != 40 {
		t.Fatalf("expected version bump and move, got %+v", moved)
	}
}

func TestMultiInstanceScene(t *testing.T) {
	s := scene.NewStore()
	sc, err := s.Get("desk")
	if err != nil {
		t.Fatal(err)
	}
	reds := 0
	for _, o := range sc.Objects {
		if o.Color == "red" {
			reds++
		}
	}
	if reds != 3 {
		t.Fatalf("expected 3 red objects (2 cups + book distractor), got %d", reds)
	}
}
