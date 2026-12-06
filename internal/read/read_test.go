package read_test

import (
	"math"
	"testing"
	"time"

	"github.com/lsafjasf/20261207/internal/chart"
	"github.com/lsafjasf/20261207/internal/extract"
	"github.com/lsafjasf/20261207/internal/mock"
	"github.com/lsafjasf/20261207/internal/read"
	"github.com/lsafjasf/20261207/internal/vision"
)

func buildReport(t *testing.T, mockID, versionID string) (*chart.AnalysisReport, mock.ChartSpec) {
	t.Helper()
	reg := mock.NewRegistry()
	spec, ok := reg.Get(mockID)
	if !ok {
		t.Fatalf("unknown mock %s", mockID)
	}
	ex := extract.Extract(mock.Render(spec))
	series := make([]read.ExpectedSeries, 0, len(spec.Series))
	for _, ser := range spec.Series {
		series = append(series, read.ExpectedSeries{Name: ser.Name, ColorHex: vision.Hex(ser.Color)})
	}
	rep := read.BuildReport(ex, read.Options{
		VersionID: versionID, ChartID: spec.ChartID, Kind: spec.Kind, Title: spec.Title,
		Series: series, Categories: spec.Categories, Now: time.Unix(1700000000, 0),
	})
	return rep, spec
}

func TestHighResReadingsAccurateAndConfident(t *testing.T) {
	rep, spec := buildReport(t, "bar-high", "cv-test-v1")
	if !rep.ReadOK || len(rep.Readings) != 8 {
		t.Fatalf("readOK=%v readings=%d failures=%+v", rep.ReadOK, len(rep.Readings), rep.Failures)
	}
	for _, r := range rep.Readings {
		if r.Estimate == nil || r.Coordinate == nil {
			t.Fatalf("bar reading missing layers: %+v", r)
		}
		if r.Confidence.Level != chart.ConfHigh || r.Confidence.Score < 0.8 {
			t.Fatalf("expected high confidence for %s, got %s %.2f", r.ID, r.Confidence.Level, r.Confidence.Score)
		}
		truth, _ := spec.GroundTruth(r.Series, r.Category)
		if math.Abs(r.Estimate.Value-truth) > 1.0 {
			t.Errorf("%s estimate %.1f vs truth %.0f", r.ID, r.Estimate.Value, truth)
		}
	}
}

func TestLowResMustQuantizeAndDowngrade(t *testing.T) {
	rep, _ := buildReport(t, "bar-low", "cv-low-v1")
	if rep.YAxis == nil || !rep.YAxis.LowResTicks {
		t.Fatal("expected low-resolution axis flag")
	}
	for _, r := range rep.Readings {
		if r.Status != chart.StatusQuantizedLowRes || r.Estimate == nil {
			t.Fatalf("%s status=%s estimate=%v", r.ID, r.Status, r.Estimate)
		}
		e := r.Estimate
		if !e.Quantized || e.Decimals != 0 {
			t.Fatalf("%s not quantized to integer grid: %+v", r.ID, e)
		}
		if math.Mod(math.Abs(e.Value), rep.YAxis.TickStep) != 0 {
			t.Fatalf("%s value %v not multiple of tick step %v", r.ID, e.Value, rep.YAxis.TickStep)
		}
		if r.Confidence.Level != chart.ConfLow || r.Confidence.Score > 0.45 {
			t.Fatalf("%s confidence not capped low: %s %.2f", r.ID, r.Confidence.Level, r.Confidence.Score)
		}
		if e.IntervalHi < e.IntervalLo {
			t.Fatalf("%s bad interval", r.ID)
		}
	}
}

func TestBrokenCoordinatesBlockAllValues(t *testing.T) {
	rep, _ := buildReport(t, "bar-broken", "cv-broken-v1")
	if rep.ExtractOK || rep.ReadOK {
		t.Fatal("broken chart must not be OK")
	}
	if len(rep.Readings) != 8 {
		t.Fatalf("expected 8 expected slots, got %d", len(rep.Readings))
	}
	for _, r := range rep.Readings {
		if r.Status != chart.StatusBlocked || r.Estimate != nil || r.Confidence.Level != chart.ConfBlocked || r.Confidence.Score != 0 {
			t.Fatalf("%s must be blocked with nil estimate: %+v", r.ID, r)
		}
		if len(r.Failures) == 0 || r.Failures[0].Code != "axis_coordinate_unavailable" {
			t.Fatalf("%s missing axis failure detail: %+v", r.ID, r.Failures)
		}
	}
}

func TestOccludedSinglePointBlocked(t *testing.T) {
	rep, _ := buildReport(t, "bar-occluded", "cv-occ-v1")
	blocked, ok := 0, 0
	for _, r := range rep.Readings {
		switch r.Status {
		case chart.StatusBlocked:
			blocked++
			if r.ID != "rd-cv-occ-v1-revenue-q3" || r.Estimate != nil {
				t.Fatalf("unexpected blocked reading %s estimate=%v", r.ID, r.Estimate)
			}
			if len(r.Failures) == 0 || r.Failures[0].Code != "point_coordinate_not_found" {
				t.Fatalf("missing point failure: %+v", r.Failures)
			}
		case chart.StatusOK:
			ok++
		}
	}
	if blocked != 1 || ok != 7 {
		t.Fatalf("blocked=%d ok=%d", blocked, ok)
	}
}

func TestLineLowAllPointsHaveCoordinates(t *testing.T) {
	rep, _ := buildReport(t, "line-low", "cv-llow-v1")
	if len(rep.Readings) != 12 {
		t.Fatalf("expected 12 line readings, got %d", len(rep.Readings))
	}
	for _, r := range rep.Readings {
		if r.Point == nil || r.Coordinate == nil || r.Estimate == nil {
			t.Fatalf("line reading %s missing geometry/estimate", r.ID)
		}
		if r.Confidence.Level != chart.ConfLow {
			t.Fatalf("line-low %s confidence %s", r.ID, r.Confidence.Level)
		}
	}
}

func TestAssessResolutionGrades(t *testing.T) {
	high := read.AssessResolution(read.LinearMapping{Slope: -0.22, Intercept: 120, TickStepV: 20, PxPerTickV: 91})
	if high.LowRes || high.Decimals != 1 || high.Quantum != 0.1 {
		t.Fatalf("high res policy = %+v", high)
	}
	low := read.AssessResolution(read.LinearMapping{Slope: -1.1, Intercept: 168, TickStepV: 20, PxPerTickV: 18})
	if !low.LowRes || low.Quantum != 20 || low.Decimals != 0 {
		t.Fatalf("low res policy = %+v", low)
	}
}

func TestCorrectionOverridesEstimate(t *testing.T) {
	rid := read.ReadingID("cv-corr-v1", "REVENUE", "Q1")
	corr := chart.Calibration{
		ID: "corr-x", VersionID: "cv-corr-v1", Kind: "reading_correction",
		ReadingID: rid, Corrected: 62, Status: "active",
	}
	ex := extract.Extract(mock.Render(mustSpec(t, "bar-high")))
	series := []read.ExpectedSeries{{Name: "REVENUE", ColorHex: "#2563eb"}, {Name: "COST", ColorHex: "#f97316"}}
	rep2 := read.BuildReport(ex, read.Options{
		VersionID: "cv-corr-v1", ChartID: "bar-quarterly", Kind: "bar", Title: "T",
		Series: series, Categories: []string{"Q1", "Q2", "Q3", "Q4"}, Corrections: []chart.Calibration{corr},
	})
	r := findReadingByID(rep2, rid)
	if r == nil || r.Status != chart.StatusManualCorrected || r.Estimate.Value != 62 || r.Estimate.Provenance != "manual_correction" {
		t.Fatalf("correction not applied: %+v", r)
	}
}

func mustSpec(t *testing.T, id string) mock.ChartSpec {
	t.Helper()
	sp, ok := mock.NewRegistry().Get(id)
	if !ok {
		t.Fatal(id)
	}
	return sp
}

func findReadingByID(rep *chart.AnalysisReport, id string) *chart.Reading {
	for i := range rep.Readings {
		if rep.Readings[i].ID == id {
			return &rep.Readings[i]
		}
	}
	return nil
}
