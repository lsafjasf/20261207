package engine

import (
	"errors"
	"testing"

	"ocrfix/internal/domain"
)

func TestApplyCorrectionBumpsVersionAndPropagates(t *testing.T) {
	eng := newTestEngine(t)
	docID := seedDoc(t, eng)

	view, err := eng.RegisterDerived(docID, RegisterDerivedInput{
		Kind:  domain.KindSummary,
		Title: "摘要",
		Spans: []SpanInput{{FragmentID: "f1", Start: 0, End: 5}},
	})
	if err != nil {
		t.Fatalf("register derived: %v", err)
	}
	if view.Stale {
		t.Fatalf("fresh derived should not be stale")
	}

	result, err := eng.ApplyCorrection(docID, CorrectionInput{
		FragmentID: "f1", Offset: 1, NewChar: "己",
	})
	if err != nil {
		t.Fatalf("apply correction: %v", err)
	}
	if result.Change.OldChar != "已" || result.Change.NewChar != "己" {
		t.Fatalf("unexpected change: %+v", result.Change)
	}
	if result.Change.Version != 2 {
		t.Fatalf("fragment version should advance to 2, got %d", result.Change.Version)
	}
	frag := eng.docs[docID].Fragments["f1"]
	if frag.Text != "自己的晴天" {
		t.Fatalf("text not corrected: %q", frag.Text)
	}
	if len(result.AffectedDownstream) != 1 || result.AffectedDownstream[0].DerivedID != view.ID {
		t.Fatalf("expected one affected downstream item, got %+v", result.AffectedDownstream)
	}
	if !result.AffectedDownstream[0].Stale {
		t.Fatalf("affected item must be flagged stale")
	}

	got, err := eng.GetDerived(docID, view.ID)
	if err != nil {
		t.Fatalf("get derived: %v", err)
	}
	if !got.Stale || len(got.ChangedDeps) != 1 {
		t.Fatalf("diagnostic missing: %+v", got.Diagnostic)
	}
	if got.Diagnostic.StaleFragmentDiffs["f1"] != 1 {
		t.Fatalf("expected version diff 1 for f1, got %+v", got.Diagnostic.StaleFragmentDiffs)
	}
	if got.Content.Text != "自已的晴天" {
		t.Fatalf("stale content must keep old render until recompute, got %q", got.Content.Text)
	}
}

func TestCorrectionRangeOnlyAffectsMatchingSpans(t *testing.T) {
	eng := newTestEngine(t)
	docID := seedDoc(t, eng)

	touched, err := eng.RegisterDerived(docID, RegisterDerivedInput{
		Kind:  domain.KindCitation,
		Title: "引用A",
		Spans: []SpanInput{{FragmentID: "f1", Start: 0, End: 2}},
	})
	if err != nil {
		t.Fatalf("register citation: %v", err)
	}
	untouched, err := eng.RegisterDerived(docID, RegisterDerivedInput{
		Kind:  domain.KindCitation,
		Title: "引用B",
		Spans: []SpanInput{{FragmentID: "f2", Start: 0, End: 2}},
	})
	if err != nil {
		t.Fatalf("register citation: %v", err)
	}

	result, err := eng.ApplyCorrection(docID, CorrectionInput{
		FragmentID: "f1", Offset: 1, NewChar: "己",
	})
	if err != nil {
		t.Fatalf("apply correction: %v", err)
	}
	if len(result.AffectedDownstream) != 1 || result.AffectedDownstream[0].DerivedID != touched.ID {
		t.Fatalf("only citation A should be affected, got %+v", result.AffectedDownstream)
	}
	viewB, _ := eng.GetDerived(docID, untouched.ID)
	if viewB.Stale {
		t.Fatalf("citation B must remain fresh")
	}
}

func TestRecomputeIsIncrementalAndClearsDiagnostics(t *testing.T) {
	eng := newTestEngine(t)
	docID := seedDoc(t, eng)

	summary, err := eng.RegisterDerived(docID, RegisterDerivedInput{
		Kind:  domain.KindSummary,
		Title: "摘要",
		Spans: []SpanInput{{FragmentID: "f1", Start: 0, End: 5}},
	})
	if err != nil {
		t.Fatalf("register summary: %v", err)
	}
	citation, err := eng.RegisterDerived(docID, RegisterDerivedInput{
		Kind:  domain.KindCitation,
		Title: "引用",
		Spans: []SpanInput{{FragmentID: "f2", Start: 0, End: 2}},
	})
	if err != nil {
		t.Fatalf("register citation: %v", err)
	}

	if _, err := eng.ApplyCorrection(docID, CorrectionInput{
		FragmentID: "f1", Offset: 1, NewChar: "己",
	}); err != nil {
		t.Fatalf("apply correction: %v", err)
	}

	one, err := eng.RecomputeOne(docID, summary.ID)
	if err != nil {
		t.Fatalf("recompute one: %v", err)
	}
	if one.Stale || one.Content.Text != "自己的晴天" {
		t.Fatalf("summary not refreshed: %+v", one)
	}
	if one.RecomputeCnt != 1 {
		t.Fatalf("recompute count = %d", one.RecomputeCnt)
	}

	all, err := eng.RecomputeAll(docID)
	if err != nil {
		t.Fatalf("recompute all: %v", err)
	}
	if all.Recomputed != 0 || all.Skipped != 2 {
		t.Fatalf("nothing stale should recompute, got %+v", all)
	}

	citeView, _ := eng.GetDerived(docID, citation.ID)
	if citeView.Content.Text != "《末日》" {
		t.Fatalf("citation render wrong: %q", citeView.Content.Text)
	}
}

func TestTableDerivedRecompute(t *testing.T) {
	eng := newTestEngine(t)
	docID := seedDoc(t, eng)

	view, err := eng.RegisterDerived(docID, RegisterDerivedInput{
		Kind:    domain.KindTable,
		Title:   "表格",
		Columns: []string{"天气"},
		Rows: [][]TableInput{{
			{Col: "天气", Span: SpanInput{FragmentID: "f1", Start: 3, End: 5}},
		}},
	})
	if err != nil {
		t.Fatalf("register table: %v", err)
	}
	if view.Content.TableRows[0].Cells[0].Value != "晴天" {
		t.Fatalf("initial table value: %+v", view.Content.TableRows)
	}

	if _, err := eng.ApplyCorrection(docID, CorrectionInput{
		FragmentID: "f1", Offset: 3, NewChar: "睛",
	}); err != nil {
		t.Fatalf("apply correction: %v", err)
	}
	recomputed, err := eng.RecomputeOne(docID, view.ID)
	if err != nil {
		t.Fatalf("recompute: %v", err)
	}
	if recomputed.Content.TableRows[0].Cells[0].Value != "睛天" {
		t.Fatalf("table cell not refreshed: %+v", recomputed.Content.TableRows)
	}
}

func TestLocksRejectConflictingCorrection(t *testing.T) {
	eng := newTestEngine(t)
	docID := seedDoc(t, eng)

	lock, err := eng.CreateLock(docID, LockInput{FragmentID: "f1", Offset: 1, Reason: "人工确认"})
	if err != nil {
		t.Fatalf("create lock: %v", err)
	}
	if lock.Value != "已" {
		t.Fatalf("locked value = %q", lock.Value)
	}

	_, err = eng.ApplyCorrection(docID, CorrectionInput{
		FragmentID: "f1", Offset: 1, NewChar: "己",
	})
	if !errors.Is(err, ErrLocked) {
		t.Fatalf("expected ErrLocked, got %v", err)
	}

	// Re-asserting the locked value is allowed.
	if _, err := eng.ApplyCorrection(docID, CorrectionInput{
		FragmentID: "f1", Offset: 1, NewChar: "已",
	}); !errors.Is(err, ErrUnchanged) {
		t.Fatalf("same value should be ErrUnchanged, got %v", err)
	}

	if err := eng.DeleteLock(docID, "f1", 1); err != nil {
		t.Fatalf("delete lock: %v", err)
	}
	if _, err := eng.ApplyCorrection(docID, CorrectionInput{
		FragmentID: "f1", Offset: 1, NewChar: "己",
	}); err != nil {
		t.Fatalf("correction after unlock: %v", err)
	}
}

func TestHistoryAndRetryDeduplication(t *testing.T) {
	eng := newTestEngine(t)
	docID := seedDoc(t, eng)

	first, err := eng.ApplyCorrection(docID, CorrectionInput{
		FragmentID: "f1", Offset: 1, NewChar: "己",
	})
	if err != nil {
		t.Fatalf("first correction: %v", err)
	}
	if first.HistoryDuplicate {
		t.Fatalf("first occurrence must not be a duplicate")
	}

	// Revert and repeat the identical change: history merges into one record.
	if _, err := eng.ApplyCorrection(docID, CorrectionInput{
		FragmentID: "f1", Offset: 1, NewChar: "已",
	}); err != nil {
		t.Fatalf("revert: %v", err)
	}
	second, err := eng.ApplyCorrection(docID, CorrectionInput{
		FragmentID: "f1", Offset: 1, NewChar: "己",
	})
	if err != nil {
		t.Fatalf("repeat correction: %v", err)
	}
	if !second.HistoryDuplicate {
		t.Fatalf("identical repeat must be flagged duplicate")
	}
	history, _ := eng.History()
	var matched *domain.HistoryRecord
	for i := range history {
		if history[i].FragmentID == "f1" && history[i].Offset == 1 &&
			history[i].OldChar == "已" && history[i].NewChar == "己" {
			matched = &history[i]
		}
	}
	if matched == nil || matched.Occurrences != 2 {
		t.Fatalf("history dedup wrong: %+v", history)
	}

	// Two identical failures merge into one retry record with retries=2.
	for i := 0; i < 2; i++ {
		_, err := eng.ApplyCorrection(docID, CorrectionInput{
			FragmentID: "f1", Offset: 99, NewChar: "x",
		})
		if !errors.Is(err, ErrRange) {
			t.Fatalf("expected range error, got %v", err)
		}
	}
	retries, _ := eng.Retries()
	var rangeRetries *domain.RetryRecord
	for i := range retries {
		if retries[i].Reason == ReasonRange {
			rangeRetries = &retries[i]
		}
	}
	if rangeRetries == nil || rangeRetries.Retries != 2 {
		t.Fatalf("retry dedup wrong: %+v", retries)
	}
}

func TestBatchFailuresDoNotRollBackAppliedItems(t *testing.T) {
	eng := newTestEngine(t)
	docID := seedDoc(t, eng)

	result, err := eng.ApplyBatch(docID, []CorrectionInput{
		{FragmentID: "f1", Offset: 1, NewChar: "己"},
		{FragmentID: "f1", Offset: 99, NewChar: "x"},
		{FragmentID: "f2", Offset: 0, NewChar: "未"},
	})
	if err != nil {
		t.Fatalf("batch: %v", err)
	}
	if result.Applied != 2 || result.Failed != 1 {
		t.Fatalf("batch counts wrong: %+v", result)
	}
	if !result.Items[0].OK || result.Items[1].OK || !result.Items[2].OK {
		t.Fatalf("batch item outcomes wrong: %+v", result.Items)
	}
	if eng.docs[docID].Fragments["f1"].Text != "自己的晴天" {
		t.Fatalf("first applied item was rolled back: %q", eng.docs[docID].Fragments["f1"].Text)
	}
	if eng.docs[docID].Fragments["f2"].Text != "未日" {
		t.Fatalf("item after failure must still apply: %q", eng.docs[docID].Fragments["f2"].Text)
	}

	// Reload from the JSON archive: committed items survive a fresh engine.
	reloaded := New(eng.store, eng.conf)
	doc, err := reloaded.GetDocument(docID)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if doc.Fragments["f1"].Text != "自己的晴天" || doc.Fragments["f1"].Version != 2 {
		t.Fatalf("persisted state wrong: %+v", doc.Fragments["f1"])
	}
	history, err := reloaded.History()
	if err != nil || len(history) != 2 {
		t.Fatalf("persisted history wrong: %+v err=%v", history, err)
	}
}

func TestValidationErrors(t *testing.T) {
	eng := newTestEngine(t)
	docID := seedDoc(t, eng)

	if _, err := eng.ApplyCorrection(docID, CorrectionInput{
		FragmentID: "f1", Offset: 0, NewChar: "多个字",
	}); !errors.Is(err, ErrValidation) {
		t.Fatalf("multi-rune new_char: %v", err)
	}
	if _, err := eng.ApplyCorrection(docID, CorrectionInput{
		FragmentID: "missing", Offset: 0, NewChar: "x",
	}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing fragment: %v", err)
	}
	if _, err := eng.ApplyCorrection(docID, CorrectionInput{
		FragmentID: "f1", Offset: 1, NewChar: "已",
	}); !errors.Is(err, ErrUnchanged) {
		t.Fatalf("unchanged char: %v", err)
	}
}
