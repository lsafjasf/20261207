package compare

import (
	"image"
	"testing"

	"visualhintwatch/internal/mock"
	"visualhintwatch/internal/review"
)

func TestRunDetectsColorAndStructureSeparately(t *testing.T) {
	engine := NewEngine(mock.DefaultScene())
	report := engine.Run()

	got := map[string]review.RegionReport{}
	for _, r := range report.Regions {
		got[r.RegionID] = r
	}

	want := map[string]struct {
		changed bool
		kind    string
	}{
		"topbar":       {true, "structure"},
		"status-badge": {true, "color"},
		"hero-title":   {true, "structure"},
		"cta-primary":  {true, "both"},
		"feature-card": {true, "structure"},
		"footer":       {false, "none"},
	}

	for id, w := range want {
		r, ok := got[id]
		if !ok {
			t.Fatalf("region %s missing from report", id)
		}
		if r.Changed != w.changed || r.Kind != w.kind {
			t.Errorf("region %s = (changed=%v kind=%s), want (changed=%v kind=%s)",
				id, r.Changed, r.Kind, w.changed, w.kind)
		}
	}

	if report.Summary.RegionsChanged != 5 {
		t.Errorf("regionsChanged = %d, want 5", report.Summary.RegionsChanged)
	}
	if report.Summary.ColorChanges != 2 || report.Summary.StructureChanges != 4 || report.Summary.BothChanges != 1 {
		t.Errorf("unexpected summary: %+v", report.Summary)
	}
}

func TestIdenticalScenesHaveNoChanges(t *testing.T) {
	scene := mock.DefaultScene()
	scene.Diffs = map[string]mock.DiffSpec{}
	engine := NewEngine(scene)
	report := engine.Run()

	for _, r := range report.Regions {
		if r.Changed {
			t.Errorf("region %s changed without any injected diff: %+v", r.RegionID, r)
		}
	}
	if report.Summary.RegionsChanged != 0 {
		t.Errorf("regionsChanged = %d, want 0", report.Summary.RegionsChanged)
	}
	if report.OverallSimilarity != 1 {
		t.Errorf("overallSimilarity = %v, want 1", report.OverallSimilarity)
	}
}

func TestOverallSimilarityIsReferenceOnly(t *testing.T) {
	report := NewEngine(mock.DefaultScene()).Run()

	// 整体相似度仍然很高（>0.8），但区域指纹仍判出 5 个失真区域，
	// 证明结论不依赖整体相似度。
	if report.OverallSimilarity <= 0.8 {
		t.Fatalf("overall similarity unexpectedly low: %v", report.OverallSimilarity)
	}
	if report.Summary.RegionsChanged != 5 {
		t.Fatalf("expected 5 changed regions despite high similarity, got %d", report.Summary.RegionsChanged)
	}
}

func TestSubtleFourPixelDriftIsDetected(t *testing.T) {
	scene := mock.DefaultScene()
	// 只保留卡片内部 4px 漂移，排除其它一切差异。
	scene.Diffs = map[string]mock.DiffSpec{
		"feature-card": {InnerDrift: image.Pt(4, 0)},
	}
	report := NewEngine(scene).Run()

	for _, r := range report.Regions {
		if r.RegionID == "feature-card" {
			if !r.Changed || r.Kind != "structure" {
				t.Fatalf("4px drift not detected: changed=%v kind=%s", r.Changed, r.Kind)
			}
			continue
		}
		if r.Changed {
			t.Errorf("region %s unexpectedly changed", r.RegionID)
		}
	}
}
