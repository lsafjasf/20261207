package main

import (
	"strings"
	"testing"
)

func loadMock(t *testing.T) *Index {
	t.Helper()
	ix := NewIndex("testrun")
	for _, f := range MockCorpus() {
		ix.IndexFile(f.Repo, f.Path, f.Content)
	}
	return ix
}

func TestSearchReturnsCitableSnippets(t *testing.T) {
	ix := loadMock(t)
	hits := ix.Search("Tokenize", "", 0)
	if len(hits) == 0 {
		t.Fatal("expected hits")
	}
	top := hits[0]
	if !top.SymbolHit || top.Snippet.Symbol != "Tokenize" {
		t.Fatalf("top hit should be the Tokenize symbol, got %+v", top.Snippet)
	}
	s := top.Snippet
	if s.Path == "" || s.Start == 0 || s.End < s.Start || !strings.Contains(s.Content, "func Tokenize") {
		t.Fatalf("snippet not citable: %+v", s)
	}
}

func TestCrossLanguageHitsKeepProvenance(t *testing.T) {
	ix := loadMock(t)
	hits := ix.Search("tokenize normalize pipeline", "", 0)
	langs := map[string]bool{}
	for _, h := range hits {
		langs[h.Snippet.Lang] = true
		if h.Snippet.SymbolID == "" || h.Snippet.Repo == "" || h.Snippet.RunID != "testrun" {
			t.Fatalf("hit lost symbol/repo/run provenance: %+v", h.Snippet)
		}
	}
	if !langs["go"] || !langs["python"] {
		t.Fatalf("expected cross-language hits, got %v", langs)
	}
}

func TestUpdateTakesOldSnippetsOffline(t *testing.T) {
	ix := loadMock(t)
	updated := "package tokenize\n\n" +
		"func Tokenize(src string) []string {\n" +
		"\treturn strings.Fields(strings.TrimSpace(src))\n" +
		"}\n"
	stale, _ := ix.IndexFile("mock/stdlib-samples", "go/tokenizer.go", updated)
	if stale == nil {
		t.Fatal("expected stale record for updated file")
	}
	if stale.OldDigest == stale.NewDigest {
		t.Fatal("digests should differ")
	}
	offline, online := 0, 0
	for _, s := range ix.snippets {
		if s.Path == "go/tokenizer.go" && s.Symbol == "Tokenize" {
			if s.Status == StatusOffline {
				offline++
			} else {
				online++
			}
		}
	}
	if offline != 1 || online != 1 {
		t.Fatalf("want 1 offline + 1 online Tokenize, got %d/%d", offline, online)
	}
	for _, h := range ix.Search("Tokenize", "", 0) {
		if h.Snippet.Status != StatusOnline {
			t.Fatal("offline snippet leaked into search results")
		}
	}
}

func TestRenameKeepsSymbolIdentity(t *testing.T) {
	ix := loadMock(t)
	before := ix.Definition("go:Tokenize")
	if before == nil {
		t.Fatal("no definition before rename")
	}
	n := ix.RenameFile("mock/stdlib-samples", "go/tokenizer.go", "go/text/tokenizer.go")
	if n == 0 {
		t.Fatal("rename moved nothing")
	}
	after := ix.Definition("go:Tokenize")
	if after == nil {
		t.Fatal("symbol identity lost after rename")
	}
	if after.ID != before.ID || after.SymbolID != before.SymbolID {
		t.Fatalf("identity changed: %+v -> %+v", before, after)
	}
	if after.Path != "go/text/tokenizer.go" || after.Status != StatusOnline {
		t.Fatalf("path not updated or snippet offline: %+v", after)
	}
}

func TestCallersAcrossLanguagesAndRepos(t *testing.T) {
	ix := loadMock(t)
	callers := ix.Callers("js:rankResults")
	if len(callers) != 1 || callers[0].Repo != "mock/web-client" {
		t.Fatalf("expected cross-repo caller searchAll, got %+v", callers)
	}
	goCallers := ix.Callers("go:Tokenize")
	if len(goCallers) != 1 || goCallers[0].Symbol != "RunPipeline" {
		t.Fatalf("expected RunPipeline caller, got %+v", goCallers)
	}
}
