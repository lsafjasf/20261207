package engine

import (
	"testing"
	"time"

	"ocrfix/internal/confusable"
	"ocrfix/internal/store"
)

func newTestEngine(t *testing.T) *Engine {
	t.Helper()
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	eng := New(st, confusable.New())
	clock := time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC)
	eng.now = func() time.Time {
		clock = clock.Add(time.Second)
		return clock
	}
	return eng
}

func seedDoc(t *testing.T, eng *Engine) string {
	t.Helper()
	doc, err := eng.CreateDocument(CreateDocumentInput{
		Title: "扫描件",
		Fragments: []FragmentInput{
			{ID: "f1", Kind: "paragraph", Text: "自已的晴天"},
			{ID: "f2", Kind: "paragraph", Text: "末日"},
		},
	})
	if err != nil {
		t.Fatalf("create document: %v", err)
	}
	return doc.ID
}
