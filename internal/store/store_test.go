package store

import (
	"testing"

	"ocrfix/internal/domain"
)

func TestDocumentRoundTrip(t *testing.T) {
	st, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	doc := &domain.Document{
		ID:        "doc-1",
		Title:     "测试",
		CreatedAt: "2026-12-07T08:00:00Z",
		UpdatedAt: "2026-12-07T08:00:00Z",
		Fragments: map[string]*domain.Fragment{
			"f1": {ID: "f1", Text: "自已", Version: 1, Kind: "paragraph"},
		},
	}
	items := []*domain.Derived{{
		ID: "der-1", DocID: "doc-1", Kind: domain.KindSummary,
		Depends:      []domain.Span{{FragmentID: "f1", Start: 0, End: 2}},
		BasisVersion: map[string]int64{"f1": 1},
		Stale:        true,
		ChangedDeps:  []domain.Span{{FragmentID: "f1", Start: 0, End: 2}},
		Content:      domain.Rendered{Text: "自已"},
	}}
	if err := st.SaveDocument(doc, items); err != nil {
		t.Fatalf("save: %v", err)
	}
	loadedDoc, loadedItems, err := st.LoadDocument("doc-1")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loadedDoc.Fragments["f1"].Text != "自已" {
		t.Fatalf("fragment mismatch: %+v", loadedDoc.Fragments)
	}
	if len(loadedItems) != 1 || !loadedItems[0].Stale {
		t.Fatalf("derived mismatch: %+v", loadedItems)
	}
	ids, err := st.ListDocuments()
	if err != nil || len(ids) != 1 || ids[0] != "doc-1" {
		t.Fatalf("list documents = %v, %v", ids, err)
	}
}

func TestArchiveRoundTrips(t *testing.T) {
	st, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	if _, err := st.LoadHistory(); !IsNotExist(err) {
		t.Fatalf("missing history should report not-exist, got %v", err)
	}
	if err := st.SaveHistory([]domain.HistoryRecord{{
		FragmentID: "f1", Offset: 1, OldChar: "已", NewChar: "己", Occurrences: 3,
	}}); err != nil {
		t.Fatalf("save history: %v", err)
	}
	history, err := st.LoadHistory()
	if err != nil || len(history) != 1 || history[0].Occurrences != 3 {
		t.Fatalf("history round trip = %+v, %v", history, err)
	}
	if err := st.SaveRetries([]domain.RetryRecord{{Reason: "locked", Retries: 2}}); err != nil {
		t.Fatalf("save retries: %v", err)
	}
	retries, err := st.LoadRetries()
	if err != nil || retries[0].Retries != 2 {
		t.Fatalf("retries round trip = %+v, %v", retries, err)
	}
	locks := map[string]domain.Lock{"f1#1": {FragmentID: "f1", Offset: 1, Value: "已"}}
	if err := st.SaveLocks(locks); err != nil {
		t.Fatalf("save locks: %v", err)
	}
	loadedLocks, err := st.LoadLocks()
	if err != nil || loadedLocks["f1#1"].Value != "已" {
		t.Fatalf("locks round trip = %+v, %v", loadedLocks, err)
	}
}
