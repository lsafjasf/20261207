package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	ix := NewIndex("testrun")
	for _, f := range MockCorpus() {
		ix.IndexFile(f.Repo, f.Path, f.Content)
	}
	store, err := NewStore(dir, "testrun")
	if err != nil {
		t.Fatal(err)
	}
	return NewServer(ix, store, "testrun"), dir
}

func TestSearchEndpointPersistsSnapshotAndReceipt(t *testing.T) {
	srv, dir := newTestServer(t)
	req := httptest.NewRequest("GET", "/search?q=Tokenize", nil)
	rec := httptest.NewRecorder()
	srv.handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var snap QuerySnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if snap.ID == "" || len(snap.Hits) == 0 || snap.RunID != "testrun" {
		t.Fatalf("bad snapshot: %+v", snap)
	}
	if _, err := os.Stat(filepath.Join(dir, "snapshots", snap.ID+".json")); err != nil {
		t.Fatalf("snapshot not persisted: %v", err)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "receipts"))
	if len(entries) == 0 {
		t.Fatal("no receipt persisted")
	}
}

func TestStagedSubmissionFlow(t *testing.T) {
	srv, dir := newTestServer(t)
	rec := httptest.NewRecorder()
	body := strings.NewReader(`{"query":"Tokenize"}`)
	req := httptest.NewRequest("POST", "/submissions", body)
	srv.handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var sub Submission
	json.Unmarshal(rec.Body.Bytes(), &sub)
	if sub.Stage != "searched" || len(sub.Hits) == 0 {
		t.Fatalf("bad stage 1: %+v", sub)
	}
	// Stage 2: jump to definition.
	rec = httptest.NewRecorder()
	srv.handler().ServeHTTP(rec, httptest.NewRequest("POST", "/submissions/"+sub.ID+"/advance", nil))
	json.Unmarshal(rec.Body.Bytes(), &sub)
	if sub.Stage != "defined" || sub.Definition == nil ||
		sub.Definition.SymbolID != sub.Hits[0].Snippet.SymbolID {
		t.Fatalf("bad stage 2: %+v", sub)
	}
	// Stage 3: callers.
	rec = httptest.NewRecorder()
	srv.handler().ServeHTTP(rec, httptest.NewRequest("POST", "/submissions/"+sub.ID+"/advance", nil))
	json.Unmarshal(rec.Body.Bytes(), &sub)
	if sub.Stage != "called" || sub.Status != "done" || len(sub.Callers) == 0 {
		t.Fatalf("bad stage 3: %+v", sub)
	}
	if sub.Callers[0].Symbol != "RunPipeline" || sub.RunID != "testrun" {
		t.Fatalf("callers/runId not preserved: %+v", sub.Callers)
	}
	if _, err := os.Stat(filepath.Join(dir, "submissions", sub.ID+".json")); err != nil {
		t.Fatalf("submission not persisted: %v", err)
	}
}

func TestUpdateEndpointPersistsStaleFile(t *testing.T) {
	srv, dir := newTestServer(t)
	updated := `{"repo":"mock/stdlib-samples","path":"go/tokenizer.go","content":"package tokenize\n\nfunc Tokenize(s string) []string {\n\treturn nil\n}\n"}`
	rec := httptest.NewRecorder()
	srv.handler().ServeHTTP(rec, httptest.NewRequest("POST", "/files/index", strings.NewReader(updated)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "stale"))
	if len(entries) != 1 {
		t.Fatalf("expected 1 stale record, got %d", len(entries))
	}
}
