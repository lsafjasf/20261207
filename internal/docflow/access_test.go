package docflow

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPermissionAndSourceEnforcement(t *testing.T) {
	svc := newTestService(t)
	doc := seed(t, svc)

	if _, err := svc.Get("bad-token", doc.ID); err == nil {
		t.Fatal("unknown token must be rejected")
	}
	if _, err := svc.ReorderColumns("token-viewer", doc.ID, source, 1,
		[]string{doc.ID + "-p1-c2", doc.ID + "-p1-c1"}); err == nil {
		t.Fatal("viewer must not adjust columns")
	}
	if _, err := svc.ReorderColumns("token-reviewer", doc.ID, "scan://other", 1,
		[]string{doc.ID + "-p1-c2", doc.ID + "-p1-c1"}); err == nil {
		t.Fatal("mismatched X-Source must be rejected")
	}
	if _, err := svc.Create("token-editor", "scan://not-allowed"); err == nil {
		t.Fatal("source outside the allow-list must be rejected")
	}
}

func TestStageGatingAndTableLink(t *testing.T) {
	svc := newTestService(t)
	doc, err := svc.Create("token-editor", source)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err = svc.Merge("token-editor", doc.ID, source); err == nil {
		t.Fatal("merge must fail at layout stage before extraction")
	}
	if _, err = svc.ReorderColumns("token-editor", doc.ID, source, 1,
		[]string{"x"}); err == nil {
		t.Fatal("column adjustment must fail before merge")
	}

	doc = seed(t, svc)
	first := doc.ID + "-t-part1"
	second := doc.ID + "-t-part2"
	doc, err = svc.LinkTable("token-editor", doc.ID, source, first, second)
	if err != nil {
		t.Fatalf("LinkTable: %v", err)
	}
	part1 := findBlock(t, doc, first)
	part2 := findBlock(t, doc, second)
	if part1.TableID == "" || part1.TableID != part2.TableID {
		t.Fatal("table parts must share a table id")
	}

	if _, err = svc.Confirm("token-editor", doc.ID, source, doc.ID+"-missing"); err == nil {
		t.Fatal("confirming a missing block must fail")
	}
}

func TestStorePersistsJSONAndReloads(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	svc := NewService(store)
	doc := seed(t, svc)

	path := filepath.Join(dir, doc.ID+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("json file not written: %v", err)
	}
	var persisted Document
	if err := json.Unmarshal(raw, &persisted); err != nil {
		t.Fatalf("persisted file is invalid JSON: %v", err)
	}
	if persisted.ID != doc.ID || len(persisted.Blocks) != len(doc.Blocks) {
		t.Fatal("persisted document does not match in-memory state")
	}

	reloaded, err := NewStore(dir)
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	got, ok := reloaded.Get(doc.ID)
	if !ok {
		t.Fatal("reloaded store lost the document")
	}
	if got.Stage != StageReview || len(got.Confirmed) != len(doc.Confirmed) {
		t.Fatal("reloaded state must preserve stage and confirmations")
	}
}
