package uncovered

import (
	"testing"
	"time"

	"mutriage/domain"
)

func TestAddFromSnapshotIsVersionScopedAndIdempotent(t *testing.T) {
	store := New()
	v1 := domain.FileVersion{Path: "a.go", Version: "v1", SHA256: "h1"}
	v2 := domain.FileVersion{Path: "a.go", Version: "v2", SHA256: "h2"}
	at := time.Now()

	snap1 := domain.CoverageSnapshot{File: v1, RunNumber: 1, TestVersion: "tv"}
	ranges := []domain.LineRange{{Start: 4, End: 5}, {Start: 9, End: 9}}
	first := store.AddFromSnapshot(snap1, ranges, at)
	if len(first) != 2 {
		t.Fatalf("added = %d, want 2", len(first))
	}
	// 同运行同区间重复登记应幂等。
	again := store.AddFromSnapshot(snap1, ranges, at)
	if len(again) != 0 {
		t.Fatalf("duplicate add = %d, want 0", len(again))
	}

	snap2 := domain.CoverageSnapshot{File: v2, RunNumber: 2, TestVersion: "tv2"}
	store.AddFromSnapshot(snap2, []domain.LineRange{{Start: 4, End: 5}}, at)

	v1Items := store.ListByVersion(v1)
	v2Items := store.ListByVersion(v2)
	if len(v1Items) != 2 || len(v2Items) != 1 {
		t.Fatalf("version-scoped items = %d/%d, want 2/1", len(v1Items), len(v2Items))
	}

	// 历史快照 ID 与运行编号必须保留。
	if v1Items[0].SnapshotID == "" || v1Items[0].RunNumber != 1 ||
		v1Items[0].State != domain.TriageOpen {
		t.Fatalf("item missing snapshot metadata: %+v", v1Items[0])
	}

	if !store.SetState(v1Items[0].ID, domain.TriageFixed, "covered by new test") {
		t.Fatal("SetState returned false for existing item")
	}
	updated := store.ListByVersion(v1)[0]
	if updated.State != domain.TriageFixed || updated.Reason == "" {
		t.Fatalf("state not updated: %+v", updated)
	}
}
