package store_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/lsafjasf/20261207/internal/chart"
	"github.com/lsafjasf/20261207/internal/store"
)

func newStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.New(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	return st
}

func TestVersionAndInterpretationRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	v := chart.ChartVersion{ID: "cv-chart-v1", ChartID: "chart", Version: "v1", Status: "active", SHA256: "abc", CreatedAt: time.Now()}
	if err := st.PutVersion(v); err != nil {
		t.Fatal(err)
	}
	it := chart.Interpretation{ID: "int-cv-chart-v1-summary", VersionID: v.ID, ChartID: "chart", Status: "valid", Text: "结论", Revision: 1}
	if err := st.PutInterpretation(it); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveRegions(v.ID, []chart.Region{{ID: "r1", Kind: "plot_area"}}); err != nil {
		t.Fatal(err)
	}

	reloaded, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := reloaded.GetVersion(v.ID)
	if !ok || got.SHA256 != "abc" || got.Status != "active" {
		t.Fatalf("version not reloaded: %+v ok=%v", got, ok)
	}
	gotIt, ok := reloaded.GetInterpretation(it.ID)
	if !ok || gotIt.Text != "结论" || gotIt.Status != "valid" {
		t.Fatalf("interpretation not reloaded: %+v", gotIt)
	}
	regions := reloaded.ListRegions(v.ID)
	if len(regions) != 1 || regions[0].ID != "r1" || regions[0].VersionID != v.ID {
		t.Fatalf("regions wrong: %+v", regions)
	}
}

func TestInvalidateBySupersededVersionsScoped(t *testing.T) {
	st := newStore(t)
	old := chart.ChartVersion{ID: "cv-c-v1", ChartID: "c", Status: "active"}
	new := chart.ChartVersion{ID: "cv-c-v2", ChartID: "c", Status: "active"}
	st.PutVersion(old)
	st.PutVersion(new)
	st.PutInterpretation(chart.Interpretation{ID: "i-old", VersionID: old.ID, ChartID: "c", Status: "valid"})
	st.PutInterpretation(chart.Interpretation{ID: "i-new", VersionID: new.ID, ChartID: "c", Status: "valid"})
	st.PutCalibration(chart.Calibration{ID: "cal-old", VersionID: old.ID, Kind: "axis", Status: "active"})

	changed, err := st.SupersedeChartVersions("c", new.ID)
	if err != nil || len(changed) != 1 || changed[0].ID != old.ID {
		t.Fatalf("supersede changed=%+v err=%v", changed, err)
	}
	cals, _ := st.MarkCalibrationsStale(old.ID)
	if len(cals) != 1 || cals[0].Status != "stale" {
		t.Fatalf("cal stale wrong: %+v", cals)
	}
	inv, err := st.InvalidateInterpretationsByVersions([]string{old.ID}, "换版", time.Now())
	if err != nil || len(inv) != 1 || inv[0].ID != "i-old" || inv[0].Status != "stale" {
		t.Fatalf("invalidate wrong: %+v err=%v", inv, err)
	}
	current := st.CurrentInterpretations("c")
	if len(current) != 1 || current[0].ID != "i-new" {
		t.Fatalf("new conclusion must remain valid, got %+v", current)
	}
	// 空版本集合是幂等 no-op。
	again, err := st.InvalidateInterpretationsByVersions(nil, "x", time.Now())
	if err != nil || again != nil {
		t.Fatalf("empty invalidation should be no-op: %v %v", again, err)
	}
}

func TestPutReportUpsert(t *testing.T) {
	st := newStore(t)
	r1 := chart.AnalysisReport{ID: "rpt-x", VersionID: "x", Summary: chart.ReportSummary{ReadingsTotal: 1}}
	if err := st.PutReport(r1); err != nil {
		t.Fatal(err)
	}
	r1.Summary.ReadingsTotal = 2
	if err := st.PutReport(r1); err != nil {
		t.Fatal(err)
	}
	got, ok := st.GetReport("rpt-x")
	if !ok || got.Summary.ReadingsTotal != 2 || len(st.ListReports()) != 1 {
		t.Fatalf("report upsert failed: %+v", got)
	}
}

func TestResetClearsCollections(t *testing.T) {
	st := newStore(t)
	st.PutVersion(chart.ChartVersion{ID: "v1"})
	if err := st.Reset(); err != nil {
		t.Fatal(err)
	}
	if len(st.ListVersions()) != 0 || len(st.ListInterpretations("")) != 0 || len(st.ListReports()) != 0 {
		t.Fatal("reset did not clear collections")
	}
}
