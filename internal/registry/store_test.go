package registry

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPersistAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.json")
	store, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateImage("img", Version{ContentHash: "h", Width: 10, Height: 20}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddRegion("img", "r1", "label", 1, Rect{X: 1, Y: 2, Width: 3, Height: 4}, false); err != nil {
		t.Fatal(err)
	}
	if err := store.Persist(); err != nil {
		t.Fatal(err)
	}

	reloaded, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	img, err := reloaded.GetImage("img")
	if err != nil {
		t.Fatal(err)
	}
	if img.Versions[1].Height != 20 {
		t.Fatalf("version not persisted: %+v", img.Versions[1])
	}
	region := img.Regions["r1"]
	if region == nil || len(region.History) != 1 {
		t.Fatalf("region snapshot not persisted: %+v", region)
	}
}

func TestApplyRegionStateAppendsSnapshot(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "registry.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateImage("img", Version{}); err != nil {
		t.Fatal(err)
	}
	original := Rect{X: 0, Y: 0, Width: 5, Height: 5}
	if _, err := store.AddRegion("img", "r", "l", 1, original, false); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ApplyRegionState("img", "r", 2, original, StatusInvalid, "cropped away"); err != nil {
		t.Fatal(err)
	}
	region, err := store.Region("img", "r")
	if err != nil {
		t.Fatal(err)
	}
	if region.Status != StatusInvalid || region.Rect != original {
		t.Fatalf("invalidated region must retain old rect: %+v", region)
	}
	if len(region.History) != 2 {
		t.Fatalf("want 2 snapshots, got %d", len(region.History))
	}
}

func TestFailureRecordRoundTrip(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "registry.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.AppendFailure(FailureRecord{ImageID: "img", Version: 2, Reason: "boom"}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(store.FailurePath())
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 {
		t.Fatal("failure file is empty")
	}
}
