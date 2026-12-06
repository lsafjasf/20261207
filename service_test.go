package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	return NewStore(t.TempDir())
}

func TestClassifyAmbiguousStaysUnclassified(t *testing.T) {
	cat, _ := classify(Features{StrokeCount: 1, ArcRatio: 0.1, AspectRatio: 1.0})
	if cat != CategoryUnclassified {
		t.Fatalf("ambiguous features classified as %s", cat)
	}
	cat, _ = classify(Features{HasArrow: true})
	if cat != CategoryEvacSign {
		t.Fatalf("arrow symbol should be evacuation sign, got %s", cat)
	}
}

func TestDetectKeepsOriginalCoordinates(t *testing.T) {
	d := MockDetector{}
	dets := d.Detect("dwg-1", 1, "standard", 10)
	if len(dets) != 10 {
		t.Fatalf("want 10 detections, got %d", len(dets))
	}
	for _, det := range dets {
		if det.BBox.Max.X <= det.BBox.Min.X || det.BBox.Max.Y <= det.BBox.Min.Y {
			t.Fatalf("invalid bbox for %s", det.ID)
		}
		if det.DrawingVersion != 1 {
			t.Fatalf("detection not bound to drawing version")
		}
	}
	// Deterministic per drawing version: same input, same coordinates.
	again := d.Detect("dwg-1", 1, "standard", 10)
	for i := range dets {
		if dets[i].BBox != again[i].BBox {
			t.Fatalf("coordinates not stable for %s", dets[i].ID)
		}
	}
}

func TestReplaceDrawingInvalidatesCoordinates(t *testing.T) {
	s := newTestStore(t)
	d := s.CreateDrawing("plan-a")
	dets := s.AddDetections(MockDetector{}.Detect(d.ID, d.Version, "standard", 5))

	if _, err := s.ReplaceDrawing(d.ID); err != nil {
		t.Fatal(err)
	}
	for _, det := range s.ListDetections(d.ID) {
		if !det.Stale {
			t.Fatalf("old detection %s should be stale after replacement", det.ID)
		}
	}
	ids := []string{dets[0].ID}
	if _, err := s.CreateBatch(ids); err == nil {
		t.Fatal("batch with stale detection should be rejected")
	}
}

func TestBatchItemByItemReview(t *testing.T) {
	s := newTestStore(t)
	d := s.CreateDrawing("plan-b")
	dets := s.AddDetections(MockDetector{}.Detect(d.ID, d.Version, "compact", 4))
	ids := make([]string, 0, len(dets))
	for _, det := range dets {
		ids = append(ids, det.ID)
	}
	b, err := s.CreateBatch(ids)
	if err != nil {
		t.Fatal(err)
	}
	if b.Done {
		t.Fatal("fresh batch should not be done")
	}
	if _, err := s.ConfirmItem(b.ID, ids[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CorrectItem(b.ID, ids[1], CategoryWindow); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmItem(b.ID, "det-not-in-batch"); err == nil {
		t.Fatal("confirming foreign detection should fail")
	}
	s.ConfirmItem(b.ID, ids[2])
	b, _ = s.ConfirmItem(b.ID, ids[3])
	if !b.Done {
		t.Fatal("batch should be done after all items reviewed")
	}
	for _, det := range s.ListDetections(d.ID) {
		if det.ID == ids[1] && det.Category != CategoryWindow {
			t.Fatal("correction did not stick")
		}
	}
}

func TestMergeLegendDeduplicatesAndPersists(t *testing.T) {
	s := newTestStore(t)
	d := s.CreateDrawing("plan-c")
	dets := s.AddDetections(MockDetector{}.Detect(d.ID, d.Version, "standard", 6))
	b, _ := s.CreateBatch([]string{dets[0].ID, dets[1].ID})
	s.ConfirmItem(b.ID, dets[0].ID)
	s.CorrectItem(b.ID, dets[1].ID, CategoryDoor)

	s.AddManualLegend([]LegendEntry{
		{Category: CategoryDoor, Label: "door", Style: "standard"},
		{Category: CategoryWindow, Label: "window", Style: "standard"},
	})
	merged, err := s.MergeLegend()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, e := range merged {
		seen[e.Key]++
	}
	for k, n := range seen {
		if n != 1 {
			t.Fatalf("duplicate legend entry for key %s", k)
		}
	}
	if _, err := os.Stat(filepath.Join(s.dir, "legend.json")); err != nil {
		t.Fatal("legend.json not persisted")
	}
	data, _ := os.ReadFile(filepath.Join(s.dir, "legend.json"))
	var loaded []LegendEntry
	if err := json.Unmarshal(data, &loaded); err != nil || len(loaded) != len(merged) {
		t.Fatal("legend.json content mismatch")
	}
}

func TestMergedCellAnomalyBlocksExport(t *testing.T) {
	s := newTestStore(t)
	d := s.CreateDrawing("plan-d")
	dets := s.AddDetections(MockDetector{}.Detect(d.ID, d.Version, "standard", 3))
	b, _ := s.CreateBatch([]string{dets[0].ID})
	// Parsed row: same cell (style+label) as the manual row below, but the
	// corrected category disagrees -> merged-cell anomaly.
	s.CorrectItem(b.ID, dets[0].ID, CategoryWindow)
	s.AddManualLegend([]LegendEntry{
		{Category: CategoryDoor, Label: "window", Style: "standard"},
	})
	if _, err := s.MergeLegend(); err != nil {
		t.Fatal(err)
	}
	run, err := s.Export()
	if err != ErrExportBlocked {
		t.Fatalf("export should be blocked, got %v", err)
	}
	if !run.Blocked || run.RunNumber != 1 || len(run.Failures) == 0 {
		t.Fatalf("run record incomplete: %+v", run)
	}
	runs := s.Runs()
	if len(runs) != 1 || runs[0].RunNumber != 1 {
		t.Fatal("blocked run not recorded for later checking")
	}

	// Resolve the anomaly, then export succeeds with the next run number.
	s.mu.Lock()
	s.legend[0].MergedRows = nil
	s.mu.Unlock()
	run, err = s.Export()
	if err != nil {
		t.Fatal(err)
	}
	if run.Blocked || run.RunNumber != 2 {
		t.Fatalf("clean export should be run 2, got %+v", run)
	}
}
