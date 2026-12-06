package store

import (
	"path/filepath"
	"testing"

	"reviewbatch/internal/domain"
)

func TestSaveAndLoadRoundTrip(t *testing.T) {
	ar, err := New(filepath.Join(t.TempDir(), "archive"))
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	st, err := ar.Load()
	if err != nil {
		t.Fatalf("load empty: %v", err)
	}
	st.Counters.Batch = 7
	st.Commits[1] = &domain.CommitNode{ID: 1, SHA: "abc", Status: domain.StatusActive}
	st.Rollbacks = append(st.Rollbacks, &domain.RollbackPoint{ID: "rb-1", BatchNo: 1, CommitID: 1})
	if err := ar.Save(st); err != nil {
		t.Fatalf("save: %v", err)
	}

	reloaded, err := ar.Load()
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.Counters.Batch != 7 {
		t.Fatalf("counter lost: %+v", reloaded.Counters)
	}
	if reloaded.Commits[1].SHA != "abc" {
		t.Fatal("commit not persisted")
	}
	if len(reloaded.Rollbacks) != 1 || reloaded.Rollbacks[0].ID != "rb-1" {
		t.Fatal("rollback point not persisted")
	}
}

func TestEmptyArchiveUsesSlices(t *testing.T) {
	ar, err := New(filepath.Join(t.TempDir(), "archive"))
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	st, err := ar.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if st.Rollbacks == nil || st.Adjustments == nil {
		t.Fatal("empty slices should not serialize as null")
	}
}
