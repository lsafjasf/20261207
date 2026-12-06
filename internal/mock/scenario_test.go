package mock

import (
	"context"
	"path/filepath"
	"testing"

	"reviewdedupe/internal/review"
)

func newTestService(t *testing.T) *review.Service {
	t.Helper()
	store := review.NewStore(filepath.Join(t.TempDir(), "state", "reviewdedupe.json"))
	service, err := review.NewService(store)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return service
}

func TestScenarioCoversDedupeRenameRebaseForceAndLeaseHistory(t *testing.T) {
	scenario, err := Load()
	if err != nil {
		t.Fatalf("Load scenario: %v", err)
	}
	if len(scenario.Steps) != 11 {
		t.Fatalf("steps = %d, want 11", len(scenario.Steps))
	}

	service := newTestService(t)
	result, err := Run(context.Background(), service)
	if err != nil {
		t.Fatalf("Run scenario: %v", err)
	}
	if problems := VerifyExpected(result, scenario); len(problems) != 0 {
		t.Fatalf("expectation problems: %v", problems)
	}
	if result.Lease == nil || result.Lease.ID != "lease-mock-48" {
		t.Fatalf("mock lease = %+v", result.Lease)
	}

	snapshot := service.Snapshot()
	if len(snapshot.Comments) != 2 {
		t.Fatalf("canonical comments = %d, want 2", len(snapshot.Comments))
	}

	var c1, c2 *review.Comment
	for _, comment := range snapshot.Comments {
		switch comment.ExternalID {
		case "rc-48-c1":
			c1 = comment
		case "rc-48-c2":
			c2 = comment
		}
	}
	if c1 == nil || c2 == nil {
		t.Fatalf("missing canonical comments: c1=%v c2=%v", c1 != nil, c2 != nil)
	}
	if c1.Anchor == nil || c1.Anchor.Path != "internal/review/processor.go" || c1.Anchor.Line != 22 || c1.Anchor.RevisionID != "rev-force" {
		t.Fatalf("C1 current anchor = %+v, want processor.go:22@rev-force", c1.Anchor)
	}
	if c1.Status != review.StatusResolved {
		t.Fatalf("C1 status = %q, want resolved by idempotent replay", c1.Status)
	}
	if c2.Assignee != "owner-chen" || c2.Status != review.StatusOpen {
		t.Fatalf("C2 = status %q assignee %q", c2.Status, c2.Assignee)
	}

	reasons := map[string]bool{}
	for _, history := range c1.AnchorHistory {
		reasons[history.Reason] = true
		if history.Valid {
			t.Fatalf("historical anchor %s:%d should not remain valid", history.Path, history.Line)
		}
		if history.Source.SubmissionID == "" || history.Source.Kind == "" {
			t.Fatalf("history %s missing source: %+v", history.ID, history.Source)
		}
		if history.ProcessingStatus == "" {
			t.Fatalf("history %s missing processing status", history.ID)
		}
		if history.Lease == nil || history.Lease.ID != "lease-mock-48" || history.Lease.Owner != "mock-review-worker" || history.Lease.Fence == 0 {
			t.Fatalf("history %s missing resource lease: %+v", history.ID, history.Lease)
		}
	}
	for _, reason := range []string{"author-edit", "context-mismatch", "file-rename", "rebase", "force-push"} {
		if !reasons[reason] {
			t.Fatalf("C1 history missing reason %q; got %v", reason, reasons)
		}
	}

	actionIDs := map[string]int{}
	for _, action := range c1.Actions {
		actionIDs[action.ID]++
	}
	if actionIDs["act-c1-resolve-1"] != 1 || actionIDs["act-c1-reopen-1"] != 1 {
		t.Fatalf("C1 actions = %+v", c1.Actions)
	}
	if len(c2.Actions) != 1 || c2.Actions[0].ID != "act-c2-assign-1" {
		t.Fatalf("C2 actions = %+v", c2.Actions)
	}
	if len(snapshot.StaleReferences) != 1 || snapshot.StaleReferences[0].Reason != "context-mismatch" {
		t.Fatalf("stale references = %+v", snapshot.StaleReferences)
	}
}

func TestScenarioReplayIsIdempotent(t *testing.T) {
	scenario, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	service := newTestService(t)
	if _, err := Run(context.Background(), service); err != nil {
		t.Fatal(err)
	}
	second, err := Run(context.Background(), service)
	if err != nil {
		t.Fatalf("replay Run: %v", err)
	}
	if len(service.Snapshot().Comments) != 2 || len(service.Snapshot().Executions) != 11 {
		t.Fatalf("replay changed aggregate state: %+v", service.Snapshot().Stats)
	}
	if problems := VerifyExpected(second, scenario); len(problems) != 0 {
		t.Fatalf("replay expectation problems: %v", problems)
	}
	var duplicateActions int
	for _, step := range second.Steps {
		duplicateActions += step.Report.DuplicateActions
	}
	if duplicateActions != scenario.Expected.DuplicateActions {
		t.Fatalf("replay duplicate actions = %d, want %d", duplicateActions, scenario.Expected.DuplicateActions)
	}
}
