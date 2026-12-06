package docflow

import (
	"testing"
)

const source = "mock://complex-layout"

func newTestService(t *testing.T) *Service {
	t.Helper()
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return NewService(store)
}

func findBlock(t *testing.T, doc *Document, id string) *Block {
	t.Helper()
	for i := range doc.Blocks {
		if doc.Blocks[i].ID == id {
			return &doc.Blocks[i]
		}
	}
	t.Fatalf("block %s not found", id)
	return nil
}

// seed runs create -> three extractions -> merge -> review.
func seed(t *testing.T, svc *Service) *Document {
	t.Helper()
	doc, err := svc.Create("token-editor", source)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	for _, kind := range []BlockType{BlockLayout, BlockTable, BlockFootnote} {
		if doc, err = svc.Extract("token-editor", doc.ID, source, kind); err != nil {
			t.Fatalf("Extract %s: %v", kind, err)
		}
	}
	if doc, err = svc.Merge("token-editor", doc.ID, source); err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if doc, err = svc.Advance("token-editor", doc.ID, source); err != nil {
		t.Fatalf("Advance: %v", err)
	}
	return doc
}

func TestReadingOrderAfterMerge(t *testing.T) {
	svc := newTestService(t)
	doc := seed(t, svc)

	if doc.Stage != StageReview {
		t.Fatalf("stage = %s, want review", doc.Stage)
	}
	left := findBlock(t, doc, doc.ID+"-b-l1")
	right := findBlock(t, doc, doc.ID+"-b-r1")
	if left.Order >= right.Order {
		t.Fatalf("left column order %d should precede right column %d", left.Order, right.Order)
	}
	page1Max, page2Min := -1, 1<<30
	for _, block := range doc.Blocks {
		if block.Page == 1 && block.Order > page1Max {
			page1Max = block.Order
		}
		if block.Page == 2 && block.Order < page2Min {
			page2Min = block.Order
		}
	}
	if page1Max >= page2Min {
		t.Fatalf("page 1 must be read before page 2: %d >= %d", page1Max, page2Min)
	}
}

func TestReorderColumnsMovesBlockAndRefs(t *testing.T) {
	svc := newTestService(t)
	doc := seed(t, svc)

	col1 := doc.ID + "-p1-c1"
	col2 := doc.ID + "-p1-c2"
	fnBefore := *findBlock(t, doc, doc.ID+"-fn-1")
	fn2Before := *findBlock(t, doc, doc.ID+"-fn-2")
	anchorBefore := fnBefore.Refs[0]
	anchor2Before := fn2Before.Refs[0]

	doc, err := svc.ReorderColumns("token-editor", doc.ID, source, 1, []string{col2, col1})
	if err != nil {
		t.Fatalf("ReorderColumns: %v", err)
	}

	fnAfter := findBlock(t, doc, doc.ID+"-fn-1")
	wantX := fnBefore.BBox.X + (310.0 - 40.0)
	if fnAfter.BBox.X != wantX {
		t.Fatalf("footnote x = %v, want %v", fnAfter.BBox.X, wantX)
	}
	if fnAfter.ColumnID != col1 {
		t.Fatalf("column id should stay attached to block, got %s", fnAfter.ColumnID)
	}
	// The anchor sits on b-l2 which lives in the same column (c1), so it
	// travels the same 270pt rightward delta.
	if fnAfter.Refs[0].SourceBBox.X != anchorBefore.SourceBBox.X+270.0 {
		t.Fatal("citation source coordinate must move with its column")
	}
	if fnAfter.Refs[0].TargetBBox.X != anchorBefore.TargetBBox.X+270.0 {
		t.Fatal("citation target coordinate must move with its column")
	}
	fn2After := findBlock(t, doc, doc.ID+"-fn-2")
	if fn2After.BBox.X != fn2Before.BBox.X-270.0 {
		t.Fatalf("right-column footnote should move left by 270, got %v -> %v",
			fn2Before.BBox.X, fn2After.BBox.X)
	}
	if fn2After.Refs[0].TargetBBox.X != anchor2Before.TargetBBox.X-270.0 {
		t.Fatal("right-column citation target must move with its column")
	}

	title := findBlock(t, doc, doc.ID+"-b-title")
	if title.BBox.X != 40 {
		t.Fatalf("full-width block should not move, x = %v", title.BBox.X)
	}
	left := findBlock(t, doc, doc.ID+"-b-l1")
	right := findBlock(t, doc, doc.ID+"-b-r1")
	if left.Order <= right.Order {
		t.Fatal("reading order must follow the corrected column order")
	}
}

func TestReparseReplacesOnlyUnconfirmedAndKeepsTableLink(t *testing.T) {
	svc := newTestService(t)
	doc := seed(t, svc)

	confirmedID := doc.ID + "-b-l1"
	doc, err := svc.Confirm("token-editor", doc.ID, source, confirmedID)
	if err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	confirmedBefore := *findBlock(t, doc, confirmedID)

	doc, err = svc.Reparse("token-editor", doc.ID, source)
	if err != nil {
		t.Fatalf("Reparse: %v", err)
	}
	if doc.AnalysisVersion != 2 {
		t.Fatalf("analysis version = %d, want 2", doc.AnalysisVersion)
	}
	confirmedAfter := findBlock(t, doc, confirmedID)
	if confirmedAfter.Text != confirmedBefore.Text || confirmedAfter.BBox != confirmedBefore.BBox {
		t.Fatal("confirmed block content and coordinates must be retained")
	}
	if confirmedAfter.Version != 1 {
		t.Fatalf("confirmed block version = %d, want old version 1", confirmedAfter.Version)
	}

	updated := findBlock(t, doc, doc.ID+"-b-r1")
	if updated.Version != 2 || updated.Text == confirmedBefore.Text {
		t.Fatal("unconfirmed block should be replaced with the new analysis")
	}

	part1 := findBlock(t, doc, doc.ID+"-t-part1")
	part2 := findBlock(t, doc, doc.ID+"-t-part2")
	if part1.TableID == "" || part1.TableID != part2.TableID {
		t.Fatal("cross-page table association must survive reparse")
	}
}

func TestLockPreservesOldValuesAndReparseKeepsSnapshot(t *testing.T) {
	svc := newTestService(t)
	doc := seed(t, svc)

	doc, err := svc.Lock("token-editor", doc.ID, source)
	if err != nil {
		t.Fatalf("Lock: %v", err)
	}
	if doc.Stage != StageLocked || doc.Locked == nil {
		t.Fatal("document should be locked with a snapshot")
	}
	lock := *doc.Locked

	doc, err = svc.Reparse("token-editor", doc.ID, source)
	if err != nil {
		t.Fatalf("Reparse after lock: %v", err)
	}
	if doc.Locked == nil {
		t.Fatal("lock snapshot must remain after reparse")
	}
	if doc.Locked.AnalysisVersion != lock.AnalysisVersion ||
		doc.Locked.ImageLocation != lock.ImageLocation ||
		doc.Locked.ResultLocation != lock.ResultLocation {
		t.Fatal("locked version, image location and result location must keep old values")
	}
	if doc.AnalysisVersion != 2 || doc.Locked.AnalysisVersion != 1 {
		t.Fatalf("live version may advance while locked version stays: live=%d locked=%d",
			doc.AnalysisVersion, doc.Locked.AnalysisVersion)
	}

	if _, err = svc.ReorderColumns("token-editor", doc.ID, source, 1,
		[]string{doc.ID + "-p1-c2", doc.ID + "-p1-c1"}); err == nil {
		t.Fatal("column adjustment must be blocked after lock")
	}
}
