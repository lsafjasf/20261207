package confusable

import "testing"

func TestCandidatesSymmetricAndSorted(t *testing.T) {
	mock := New()

	got := mock.Candidates("己")
	want := []string{"已", "巳"}
	if len(got) != len(want) {
		t.Fatalf("candidates for 己 = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("candidates for 己 = %v, want %v", got, want)
		}
	}
	if !mock.IsSimilar("已", "己") || !mock.IsSimilar("己", "已") {
		t.Fatalf("similarity must be symmetric")
	}
	if mock.IsSimilar("己", "x") {
		t.Fatalf("unrelated characters must not be similar")
	}
	if mock.Candidates("无此字") != nil {
		t.Fatalf("unknown character should have no candidates")
	}
}

func TestSnapshotIsCopy(t *testing.T) {
	mock := New()
	snap := mock.Snapshot()
	snap["己"] = append(snap["己"], "tampered")
	if mock.IsSimilar("己", "tampered") {
		t.Fatalf("snapshot must be an independent copy")
	}
}
