package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func timeNow() time.Time { return time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC) }

func testStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	s, err := NewStore(filepath.Join(dir, "state.json"), filepath.Join(dir, "deliveries"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return s
}

func sampleQuery() QueryPayload {
	now := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	return QueryPayload{
		Title:      "2026 Q3 区域销售额",
		Unit:       "万元",
		TimeWindow: TimeWindow{Start: now, End: end},
		Fields: []FieldSpec{
			{Field: "amount", Label: "销售额", Unit: "万元", Agg: "sum", DataType: "number"},
		},
		Series: []Series{
			{Key: "east", Label: "华东", Unit: "万元", Points: []SeriesPoint{{At: now, Value: 1}}},
			{Key: "south", Label: "华南", Unit: "万元", Points: []SeriesPoint{{At: now, Value: 2}}},
		},
	}
}

func goodConfig(q QueryPayload) ChartConfig {
	legend := make([]LegendEntry, 0, len(q.Series))
	for _, s := range q.Series {
		legend = append(legend, LegendEntry{Key: s.Key, Label: s.Label})
	}
	return ChartConfig{Title: q.Title, Unit: q.Unit, Legend: legend, TimeWindow: q.TimeWindow}
}

func TestLockSnapshotDedupAndVersion(t *testing.T) {
	s := testStore(t)
	now := time.Now().UTC()
	req := lockRequest{QueryID: "q1", Query: sampleQuery()}

	first, reused, err := s.lockSnapshot(req, now)
	if err != nil || reused {
		t.Fatalf("first lock: reused=%v err=%v", reused, err)
	}
	if first.Version != 1 {
		t.Fatalf("version = %d, want 1", first.Version)
	}
	second, reused, err := s.lockSnapshot(req, now.Add(time.Minute))
	if err != nil || !reused || second.ID != first.ID {
		t.Fatalf("identical payload must de-duplicate: reused=%v err=%v", reused, err)
	}
}

func TestCompareConfigDetectsAllFourItems(t *testing.T) {
	q := sampleQuery()
	snap := &QuerySnapshot{ID: "snap-x", Query: q}

	bad := ChartConfig{
		Title: "错误标题",
		Unit:  "元",
		Legend: []LegendEntry{
			{Key: "east", Label: "华东大区"},
			{Key: "mars", Label: "火星区"},
		},
		TimeWindow: TimeWindow{Start: q.TimeWindow.Start, End: q.TimeWindow.End.Add(time.Hour)},
	}
	conflicts := compareConfig(snap, bad)
	items := map[string]int{}
	var fabricated *Conflict
	for i := range conflicts {
		items[conflicts[i].Item]++
		if conflicts[i].Kind == KindFabricatedLegend {
			fabricated = &conflicts[i]
		}
	}
	for _, item := range []string{ItemTitle, ItemUnit, ItemLegend, ItemTimeWindow} {
		if items[item] == 0 {
			t.Errorf("expected conflict on %s", item)
		}
	}
	if fabricated == nil {
		t.Fatal("fabricated legend not detected")
	}
	if fabricated.Confirmable {
		t.Error("fabricated legend must not be confirmable")
	}
	// Missing legend (south absent) must be reported, never synthesized.
	foundMissing := false
	for _, c := range conflicts {
		if c.Kind == KindMissingLegend {
			foundMissing = true
		}
	}
	if !foundMissing {
		t.Error("missing legend must be reported rather than invented")
	}

	if len(compareConfig(snap, goodConfig(q))) != 0 {
		t.Error("matching config must produce zero conflicts")
	}
}

func TestConfirmAndDeliveryGate(t *testing.T) {
	s := testStore(t)
	now := time.Now().UTC()
	q := sampleQuery()
	snap, _, err := s.lockSnapshot(lockRequest{QueryID: "q1", Query: q}, now)
	if err != nil {
		t.Fatal(err)
	}

	bad := goodConfig(q)
	bad.Title = "错误标题"
	bad.Legend = append(bad.Legend, LegendEntry{Key: "mars", Label: "火星区"})
	cand, conflicts, err := s.createCandidate(snap, bad, "manual", "tester", true, now)
	if err != nil {
		t.Fatal(err)
	}
	if cand.Status != CandidateConflicted {
		t.Fatalf("status = %s, want conflicted", cand.Status)
	}

	var titleConflict, fabricated *Conflict
	for i := range conflicts {
		switch conflicts[i].Kind {
		case KindFabricatedLegend:
			fabricated = s.conflictByID(conflicts[i].ID)
		case KindMismatch:
			if conflicts[i].Item == ItemTitle {
				titleConflict = s.conflictByID(conflicts[i].ID)
			}
		}
	}
	if _, err := s.confirmConflict(fabricated.ID, confirmRequest{Caller: "u", Decision: StatusConfirmed}, now); err == nil {
		t.Error("fabricated legend confirmation must be rejected")
	}
	if _, err := s.confirmConflict(titleConflict.ID, confirmRequest{Caller: "u", Decision: StatusConfirmed}, now); err != nil {
		t.Fatalf("confirm title conflict: %v", err)
	}

	report, err := s.validateCandidate(cand.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if report.Valid || len(report.FabricatedLegends) != 1 {
		t.Fatalf("candidate with fabricated legend must stay blocked: %+v", report)
	}
	if _, err := s.deliverCandidate(cand.ID, "u", now); err == nil {
		t.Fatal("delivery must be blocked before validation passes")
	}

	good, _, err := s.createCandidate(snap, goodConfig(q), "manual", "tester", true, now.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	report, err = s.validateCandidate(good.ID, now)
	if err != nil || !report.Valid {
		t.Fatalf("clean candidate must validate: %+v err=%v", report, err)
	}
	delivery, err := s.deliverCandidate(good.ID, "u", now)
	if err != nil {
		t.Fatalf("deliver: %v", err)
	}
	b, err := os.ReadFile(delivery.Path)
	if err != nil {
		t.Fatal(err)
	}
	var doc deliveredChart
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Chart.Title != q.Title || doc.SnapshotID != snap.ID {
		t.Fatal("delivered JSON does not match locked snapshot")
	}
}
