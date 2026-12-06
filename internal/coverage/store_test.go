package coverage

import (
	"testing"
	"time"

	"mutriage/domain"
)

func TestSnapshotKeptPerFileVersion(t *testing.T) {
	store := New()
	v1 := domain.FileVersion{Path: "a.go", Version: "v1", SHA256: "h1"}
	v2 := domain.FileVersion{Path: "a.go", Version: "v2", SHA256: "h2"}
	run1 := domain.Run{Number: 1, TestVersion: "tv1"}
	run2 := domain.Run{Number: 2, TestVersion: "tv2"}
	at := time.Now()

	store.Add(v1, run1, []int{1, 2}, []int{1, 2, 3}, at)
	store.Add(v2, run2, []int{1}, []int{1, 3}, at)

	v1History := store.Snapshots(v1)
	v2History := store.Snapshots(v2)
	if len(v1History) != 1 || len(v2History) != 1 {
		t.Fatalf("version histories = %d/%d, want 1/1", len(v1History), len(v2History))
	}
	// 新版本不得覆盖旧版本快照。
	if v1History[0].CoveragePct != 2.0/3.0 {
		t.Fatalf("v1 coverage = %v, want 2/3", v1History[0].CoveragePct)
	}
	if v2History[0].CoveragePct != 0.5 {
		t.Fatalf("v2 coverage = %v, want 0.5", v2History[0].CoveragePct)
	}

	latest, ok := store.Latest(v1)
	if !ok || latest.RunNumber != 1 {
		t.Fatalf("v1 latest = %+v ok=%v", latest, ok)
	}
}

func TestUncoveredRanges(t *testing.T) {
	snap := domain.CoverageSnapshot{CoveredLines: []int{2, 3, 7}}
	got := UncoveredRanges(snap, []int{1, 2, 3, 4, 5, 7, 9})
	want := []domain.LineRange{
		{Start: 1, End: 1},
		{Start: 4, End: 5},
		{Start: 9, End: 9},
	}
	if len(got) != len(want) {
		t.Fatalf("ranges = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("range %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestAddDeduplicatesAndSortsCoveredLines(t *testing.T) {
	store := New()
	fv := domain.FileVersion{Path: "a.go", Version: "v1", SHA256: "h1"}
	snap := store.Add(fv, domain.Run{Number: 1, TestVersion: "tv"},
		[]int{3, 3, 1, 2}, []int{1, 2, 3, 4}, time.Now())
	want := []int{1, 2, 3}
	if len(snap.CoveredLines) != len(want) {
		t.Fatalf("covered = %v, want %v", snap.CoveredLines, want)
	}
	for i := range want {
		if snap.CoveredLines[i] != want[i] {
			t.Fatalf("covered[%d] = %d, want %d", i, snap.CoveredLines[i], want[i])
		}
	}
}
