package adr

import "testing"

func TestRollbackKeepsFullHistory(t *testing.T) {
	svc := newTestService(t)
	d, _ := svc.Create(baseCreate("adr-0001"))
	originalDecision := d.Versions[0].Decision

	if _, err := svc.Update("adr-0001", UpdateInput{
		Title: "T", Context: "C", Decision: "changed", Consequences: "Q",
		Status: StatusAccepted,
	}); err != nil {
		t.Fatal(err)
	}
	rb, err := svc.Rollback("adr-0001", 1, "revert after incident")
	if err != nil {
		t.Fatal(err)
	}
	if rb.Current != 3 || len(rb.Versions) != 3 {
		t.Fatalf("rollback must append a version, got current=%d versions=%d", rb.Current, len(rb.Versions))
	}
	if rb.Latest().Decision != originalDecision {
		t.Fatal("rolled-back content must match version 1")
	}
	if len(rb.History) != 3 {
		t.Fatalf("history events must never be deleted, got %d", len(rb.History))
	}
	last := rb.History[2]
	if last.Kind != "rollback" || last.Reason != "revert after incident" {
		t.Fatalf("rollback event missing reason: %+v", last)
	}
	if len(last.Diffs) == 0 {
		t.Fatal("rollback event must record the diff scope")
	}
}

func TestDeprecatedDecisionRemainsReadable(t *testing.T) {
	svc := newTestService(t)
	svc.Create(baseCreate("adr-0001"))
	if _, err := svc.Deprecate("adr-0001", "obsolete stack"); err != nil {
		t.Fatal(err)
	}

	snap, err := svc.VersionView("adr-0001", 1)
	if err != nil {
		t.Fatalf("historical version must stay readable: %v", err)
	}
	if snap.Status != StatusAccepted {
		t.Fatalf("version 1 snapshot should retain its original status, got %s", snap.Status)
	}
	d, err := svc.Get("adr-0001")
	if err != nil {
		t.Fatal(err)
	}
	if d.Latest().Status != StatusDeprecated || d.DeprecatedAt == nil {
		t.Fatal("latest version should be deprecated with timestamp")
	}
	if _, err := svc.Update("adr-0001", UpdateInput{Status: StatusAccepted}); err != ErrDeprecated {
		t.Fatalf("deprecated decision must reject edits, got %v", err)
	}
}

func TestBatchRecordsSuccessAndFailure(t *testing.T) {
	svc := newTestService(t)
	svc.Create(baseCreate("adr-0001"))

	b, err := svc.ProcessBatch(BatchInput{
		Source: "manual-review-2026-12-07.json",
		Items: []BatchItem{
			{DecisionID: "adr-0001", Action: "conclude", Conclusion: "team approved"},
			{DecisionID: "adr-0001", Action: "deprecate", Reason: "replaced"},
			{DecisionID: "adr-missing", Action: "conclude"},
			{DecisionID: "adr-0001", Action: "deprecate", Reason: "again"},
			{DecisionID: "adr-0001", Action: "weird"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if b.Total != 5 || b.Succeeded != 2 || b.Failed != 3 {
		t.Fatalf("unexpected counts: total=%d ok=%d fail=%d", b.Total, b.Succeeded, b.Failed)
	}
	if b.Status != "partial" || len(b.FailureLog) != 3 {
		t.Fatalf("batch must keep failure log, got status=%s failures=%d", b.Status, len(b.FailureLog))
	}

	d, _ := svc.Get("adr-0001")
	var hasBatchLink bool
	for _, h := range d.History {
		if h.BatchID == b.ID && h.Kind == "deprecated" && h.Reason == "replaced" {
			hasBatchLink = true
		}
	}
	if !hasBatchLink {
		t.Fatal("decision history must link back to the batch and keep the reason")
	}
}
