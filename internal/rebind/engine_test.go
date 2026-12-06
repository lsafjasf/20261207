package rebind

import (
	"path/filepath"
	"testing"

	"imagerebind/internal/imagestore"
	"imagerebind/internal/imaging"
	"imagerebind/internal/mockdata"
	"imagerebind/internal/mockmodel"
	"imagerebind/internal/registry"
)

func newTestEngine(t *testing.T, failureRate float64) (*Engine, *registry.Store) {
	t.Helper()
	dir := t.TempDir()
	store, err := registry.NewStore(filepath.Join(dir, "registry.json"))
	if err != nil {
		t.Fatal(err)
	}
	images, err := imagestore.New(filepath.Join(dir, "images"))
	if err != nil {
		t.Fatal(err)
	}
	model := mockmodel.NewModel(store.FailurePath())
	model.FailureRate = failureRate
	engine, err := New(store, images, model, filepath.Join(dir, "outbox"))
	if err != nil {
		t.Fatal(err)
	}
	return engine, store
}

func sampleByKind(t *testing.T, samples []mockdata.Sample, kind imaging.Kind) *imaging.DecodedImage {
	t.Helper()
	for _, s := range samples {
		if s.Kind == kind {
			decoded, err := imaging.Decode(s.Encoded)
			if err != nil {
				t.Fatal(err)
			}
			return decoded
		}
	}
	t.Fatalf("sample %s not found", kind)
	return nil
}

func TestCropInvalidatesUnmappableAndKeepsOldReference(t *testing.T) {
	engine, store := newTestEngine(t, 0)
	base, samples, err := mockdata.BuildSamples()
	if err != nil {
		t.Fatal(err)
	}
	const id = "img"
	if _, err := engine.RegisterImage(id, base); err != nil {
		t.Fatal(err)
	}
	oldRect := registry.Rect{X: 2, Y: 2, Width: 10, Height: 10}
	if _, err := store.AddRegion(id, "edge", "edge marker", 1, oldRect, false); err != nil {
		t.Fatal(err)
	}

	report, err := engine.AddVersion(id, sampleByKind(t, samples, imaging.KindCrop))
	if err != nil {
		t.Fatal(err)
	}
	if report.Image.Transform.Kind != imaging.KindCrop {
		t.Fatalf("want crop transform, got %s", report.Image.Transform.Kind)
	}
	diff := report.Regions[0]
	if diff.Mapped || diff.StatusAfter != registry.StatusInvalid {
		t.Fatalf("unmappable region must be invalid, got %+v", diff)
	}

	region, err := store.Region(id, "edge")
	if err != nil {
		t.Fatal(err)
	}
	if region.Rect != oldRect {
		t.Fatalf("old reference must be retained, got %+v", region.Rect)
	}
	if len(region.History) != 2 || region.History[0].Rect != oldRect {
		t.Fatalf("snapshots must preserve the old reference: %+v", region.History)
	}
	if diff.Suggestion == nil {
		t.Fatal("unlocked invalid region should receive a model suggestion")
	}
}

func TestLockedRegionSkipsModelReidentification(t *testing.T) {
	engine, store := newTestEngine(t, 0)
	base, samples, err := mockdata.BuildSamples()
	if err != nil {
		t.Fatal(err)
	}
	const id = "img"
	if _, err := engine.RegisterImage(id, base); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddRegion(id, "locked-edge", "locked marker", 1,
		registry.Rect{X: 2, Y: 2, Width: 8, Height: 8}, true); err != nil {
		t.Fatal(err)
	}

	report, err := engine.AddVersion(id, sampleByKind(t, samples, imaging.KindCrop))
	if err != nil {
		t.Fatal(err)
	}
	diff := report.Regions[0]
	if !diff.Locked || diff.ModelSuggested || diff.Suggestion != nil {
		t.Fatalf("locked region must not be touched by the model: %+v", diff)
	}
	if diff.StatusAfter != registry.StatusInvalid {
		t.Fatal("unmappable locked region must still be invalidated")
	}
}

func TestMappableRegionsFollowTransform(t *testing.T) {
	engine, store := newTestEngine(t, 0)
	base, samples, err := mockdata.BuildSamples()
	if err != nil {
		t.Fatal(err)
	}
	const id = "img"
	if _, err := engine.RegisterImage(id, base); err != nil {
		t.Fatal(err)
	}
	original := registry.Rect{X: 40, Y: 40, Width: 16, Height: 14}
	if _, err := store.AddRegion(id, "inside", "kept block", 1, original, false); err != nil {
		t.Fatal(err)
	}

	report, err := engine.AddVersion(id, sampleByKind(t, samples, imaging.KindCrop))
	if err != nil {
		t.Fatal(err)
	}
	diff := report.Regions[0]
	if !diff.Mapped || diff.StatusAfter != registry.StatusActive {
		t.Fatalf("mappable region must stay active: %+v", diff)
	}
	if diff.RectAfter == original {
		t.Fatal("mapped rectangle must change with the transform")
	}
}

func TestInvalidRegionDoesNotReviveOnLaterMappableVariant(t *testing.T) {
	engine, store := newTestEngine(t, 0)
	base, samples, err := mockdata.BuildSamples()
	if err != nil {
		t.Fatal(err)
	}
	const id = "img"
	if _, err := engine.RegisterImage(id, base); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddRegion(id, "edge", "edge marker", 1,
		registry.Rect{X: 2, Y: 2, Width: 6, Height: 6}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.AddVersion(id, sampleByKind(t, samples, imaging.KindCrop)); err != nil {
		t.Fatal(err)
	}
	// A plain re-encode is trivially mappable, but must not resurrect the region.
	if _, err := engine.AddVersion(id, sampleByKind(t, samples, imaging.KindReencode)); err != nil {
		t.Fatal(err)
	}
	region, err := store.Region(id, "edge")
	if err != nil {
		t.Fatal(err)
	}
	if region.Status != registry.StatusInvalid {
		t.Fatalf("invalid region revived automatically: %s", region.Status)
	}
}

func TestReportDeliveredToOutbox(t *testing.T) {
	engine, _ := newTestEngine(t, 0)
	base, samples, err := mockdata.BuildSamples()
	if err != nil {
		t.Fatal(err)
	}
	const id = "img"
	if _, err := engine.RegisterImage(id, base); err != nil {
		t.Fatal(err)
	}
	report, err := engine.AddVersion(id, sampleByKind(t, samples, imaging.KindScale))
	if err != nil {
		t.Fatal(err)
	}
	if report.OutboxPath == "" {
		t.Fatal("report must record its outbox path")
	}
	if report.Image.ContentHashBefore == report.Image.ContentHashAfter {
		t.Fatal("content hashes of distinct versions must differ")
	}
}

func TestForcedFailureIsRecorded(t *testing.T) {
	engine, store := newTestEngine(t, 0)
	model := engine.Model.(*mockmodel.Model)
	base, samples, err := mockdata.BuildSamples()
	if err != nil {
		t.Fatal(err)
	}
	const id = "img"
	if _, err := engine.RegisterImage(id, base); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddRegion(id, "edge", "edge marker", 1,
		registry.Rect{X: 2, Y: 2, Width: 6, Height: 6}, false); err != nil {
		t.Fatal(err)
	}
	model.ForceNextFailure()
	report, err := engine.AddVersion(id, sampleByKind(t, samples, imaging.KindCrop))
	if err != nil {
		t.Fatal(err)
	}
	if report.ModelFailures != 1 {
		t.Fatalf("want 1 model failure, got %d", report.ModelFailures)
	}
	failures, err := mockmodel.ReadFailures(store.FailurePath())
	if err != nil {
		t.Fatal(err)
	}
	if len(failures) != 1 || failures[0].ImageID != id {
		t.Fatalf("failure record mismatch: %+v", failures)
	}
}
