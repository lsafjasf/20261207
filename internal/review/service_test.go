package review

import (
	"os"
	"path/filepath"
	"testing"

	"datasetreview/internal/domain"
	"datasetreview/internal/mockbbox"
	"datasetreview/internal/store"
)

const seedSamples = `{
  "samples": [
    {"id":"img-0001","category":"vehicle","source":"openimages","annotationVersion":"v3","license":"CC-BY-4.0","contentHash":"h1","status":"disputed","label":"car","createdAt":"2026-11-01T00:00:00Z","updatedAt":"2026-11-01T00:00:00Z",
     "modelCandidate":{"model":"m","label":"truck","confidence":0.8,"generatedAt":"2026-11-01T00:00:00Z"}},
    {"id":"img-0002","category":"vehicle","source":"openimages","annotationVersion":"v3","license":"CC-BY-4.0","contentHash":"h1","status":"approved","label":"car","createdAt":"2026-11-01T00:00:00Z","updatedAt":"2026-11-01T00:00:00Z"},
    {"id":"img-0003","category":"signage","source":"partner-feed","annotationVersion":"v2","license":"Proprietary-A","contentHash":"h2","status":"quarantined","label":"stop-sign","createdAt":"2026-11-01T00:00:00Z","updatedAt":"2026-11-01T00:00:00Z",
     "arbitrations":[{"arbitrator":"reviewer-zhao","decision":"quarantine","reason":"low quality","at":"2026-11-02T00:00:00Z"}]}
  ]
}`

const seedTargets = `{
  "targets": [
    {"category":"vehicle","source":"openimages","annotationVersion":"v3","target":5},
    {"category":"signage","source":"partner-feed","annotationVersion":"v2","target":2}
  ]
}`

const seedBBoxes = `{
  "bboxes": [
    {"sampleId":"img-0001","label":"car","x":1,"y":2,"width":10,"height":20,"score":0.9,"source":"local-mock"}
  ]
}`

func newTestService(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	for name, body := range map[string]string{
		"samples.json":          seedSamples,
		"coverage_targets.json": seedTargets,
		"mock_bboxes.json":      seedBBoxes,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return New(st, mockbbox.New(st))
}

func TestCoverageGapsExcludesQuarantine(t *testing.T) {
	svc := newTestService(t)
	report := svc.CoverageGaps()

	var vehicle, signage *GapRow
	for i := range report.Rows {
		switch report.Rows[i].Category {
		case "vehicle":
			vehicle = &report.Rows[i]
		case "signage":
			signage = &report.Rows[i]
		}
	}
	if vehicle == nil || signage == nil {
		t.Fatal("missing expected gap rows")
	}
	if vehicle.Actual != 2 || vehicle.Gap != 3 {
		t.Errorf("vehicle slice: actual=%d gap=%d, want 2/3", vehicle.Actual, vehicle.Gap)
	}
	if signage.Actual != 0 || signage.Gap != 2 {
		t.Errorf("quarantined sample must not count: actual=%d gap=%d", signage.Actual, signage.Gap)
	}
	if report.Totals.QuarantinedSamples != 1 || report.Totals.ReviewableSamples != 2 {
		t.Errorf("unexpected totals: %+v", report.Totals)
	}
}

func TestArbitrateQuarantineKeepsArbitratorAndExcludesTraining(t *testing.T) {
	svc := newTestService(t)

	updated, err := svc.Arbitrate("img-0001", ArbitrationRequest{
		Arbitrator: "reviewer-chen",
		Decision:   domain.DecisionQuarantine,
		Reason:     "unresolvable",
	})
	if err != nil {
		t.Fatalf("arbitrate: %v", err)
	}
	if updated.Status != domain.StatusQuarantined {
		t.Fatalf("status=%s, want quarantined", updated.Status)
	}
	if len(updated.Arbitrations) != 1 || updated.Arbitrations[0].Arbitrator != "reviewer-chen" {
		t.Fatal("arbitrator identity not retained")
	}

	for _, entry := range svc.TrainingSet() {
		if entry.SampleID == "img-0001" || entry.SampleID == "img-0003" {
			t.Fatalf("quarantined sample %s leaked into training export", entry.SampleID)
		}
	}

	quarantine := svc.Quarantine()
	if len(quarantine) != 2 {
		t.Fatalf("quarantine size=%d, want 2", len(quarantine))
	}
}

func TestModelCandidateIsAdvisoryOnly(t *testing.T) {
	svc := newTestService(t)

	// Without an explicit label or explicit acceptance the correction is invalid.
	if _, err := svc.Arbitrate("img-0001", ArbitrationRequest{
		Arbitrator: "reviewer-chen",
		Decision:   domain.DecisionCorrect,
	}); err != ErrBadDecision {
		t.Fatalf("expected ErrBadDecision, got %v", err)
	}

	// Explicit human acceptance of the advisory label is allowed.
	updated, err := svc.Arbitrate("img-0001", ArbitrationRequest{
		Arbitrator:        "reviewer-chen",
		Decision:          domain.DecisionCorrect,
		UseModelCandidate: true,
	})
	if err != nil {
		t.Fatalf("arbitrate: %v", err)
	}
	if updated.Label != "truck" || updated.Status != domain.StatusApproved {
		t.Fatalf("unexpected result: label=%q status=%q", updated.Label, updated.Status)
	}
}

func TestDisputeQueueAndNonDisputedGuard(t *testing.T) {
	svc := newTestService(t)
	disputes := svc.ReviewableDisputes()
	if len(disputes) != 1 || disputes[0].ID != "img-0001" {
		t.Fatalf("unexpected dispute queue: %+v", disputes)
	}

	if _, err := svc.Arbitrate("img-0002", ArbitrationRequest{
		Arbitrator: "reviewer-chen",
		Decision:   domain.DecisionUphold,
	}); err != ErrNotDisputed {
		t.Fatalf("expected ErrNotDisputed, got %v", err)
	}
}

func TestMockBBoxesAreLocal(t *testing.T) {
	svc := newTestService(t)
	boxes, err := svc.MockBBoxes("img-0001")
	if err != nil {
		t.Fatalf("mock bboxes: %v", err)
	}
	if len(boxes) != 1 || boxes[0].Source != "local-mock" {
		t.Fatalf("unexpected boxes: %+v", boxes)
	}

	// Samples without a mock entry return an empty list, not an error.
	empty, err := svc.MockBBoxes("img-0002")
	if err != nil || len(empty) != 0 {
		t.Fatalf("expected empty mock, got %v / %v", empty, err)
	}
}
