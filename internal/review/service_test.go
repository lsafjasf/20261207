package review

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	store := NewStore(filepath.Join(t.TempDir(), "reviewdedupe.json"))
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	clock := time.Date(2026, time.December, 7, 1, 0, 0, 0, time.FixedZone("CST", 8*3600))
	service.SetClock(func() time.Time { return clock })
	return service
}

func TestDedupeKeyUsesLineTypeAndSuggestedVersion(t *testing.T) {
	first := DedupeKey("repo", "internal/a.go", 17, "Bug", "v1")
	second := DedupeKey("repo", "./internal/a.go", 17, "bug", " v1 ")
	if first != second {
		t.Fatalf("normalized keys differ: %q vs %q", first, second)
	}
	otherLine := DedupeKey("repo", "internal/a.go", 18, "bug", "v1")
	otherType := DedupeKey("repo", "internal/a.go", 17, "style", "v1")
	otherVersion := DedupeKey("repo", "internal/a.go", 17, "bug", "v2")
	for _, key := range []string{otherLine, otherType, otherVersion} {
		if key == first {
			t.Fatalf("distinct identity produced same key %q", key)
		}
	}
}

func TestApplySubmissionDeduplicatesAndUpdatesOnlyCanonicalComment(t *testing.T) {
	service := newTestService(t)
	now := time.Date(2026, 12, 7, 1, 0, 0, 0, time.FixedZone("CST", 8*3600))
	revision := Revision{ID: "rev-1", CommitSHA: strings.Repeat("a", 40), CreatedAt: now}
	first, err := service.ApplySubmission(Submission{
		ID: "sub-1", Repo: "repo", Round: 1, SubmittedAt: now, Revision: revision,
		Comments: []IncomingComment{{
			ID: "ext-1", Path: "a.go", Line: 10, IssueType: "bug", SuggestedVersion: "v1",
			Title: "first", Body: "body", Reviewer: "bot",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.Created != 1 || len(first.Comments) != 1 {
		t.Fatalf("first report = %+v", first)
	}
	key := DedupeKey("repo", "a.go", 10, "bug", "v1")

	second, err := service.ApplySubmission(Submission{
		ID: "sub-2", Repo: "repo", Round: 2, SubmittedAt: now.Add(5 * time.Minute),
		Revision: Revision{ID: "rev-1", CommitSHA: strings.Repeat("a", 40), CreatedAt: now},
		Comments: []IncomingComment{{
			ID: "ext-2", Path: "./a.go", Line: 10, IssueType: "bug", SuggestedVersion: "v1",
			Title: "updated title", Body: "updated body", Reviewer: "other-bot",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.Created != 0 || second.Merged != 1 {
		t.Fatalf("duplicate report = created %d merged %d", second.Created, second.Merged)
	}
	snapshot := service.Snapshot()
	if len(snapshot.Comments) != 1 {
		t.Fatalf("comments = %d, want one canonical", len(snapshot.Comments))
	}
	comment := snapshot.Comments[0]
	if comment.DedupeKey != key || comment.Occurrences != 2 || comment.Title != "updated title" {
		t.Fatalf("canonical comment = %+v", comment)
	}
	if len(comment.Sources) != 2 {
		t.Fatalf("sources = %d, want two submission sources", len(comment.Sources))
	}

	replayed, err := service.ApplySubmission(Submission{
		ID: "sub-2", Repo: "repo", Revision: revision,
		Comments: []IncomingComment{{Path: "a.go", Line: 10, IssueType: "bug", SuggestedVersion: "v1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if replayed.Execution.ID != second.Execution.ID || len(service.Snapshot().Executions) != 2 {
		t.Fatalf("submission replay was not idempotent: %+v", replayed.Execution)
	}
}

func TestActionDeduplicationStatusAndLeaseGuard(t *testing.T) {
	service := newTestService(t)
	now := time.Date(2026, 12, 7, 1, 0, 0, 0, time.FixedZone("CST", 8*3600))
	report, err := service.ApplySubmission(Submission{
		ID: "sub-actions", Repo: "repo", SubmittedAt: now,
		Revision: Revision{ID: "rev", CommitSHA: strings.Repeat("b", 40)},
		Comments: []IncomingComment{{Path: "a.go", Line: 1, IssueType: "bug", SuggestedVersion: "v1", Title: "t"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	commentID := report.Comments[0].ID

	lease, err := service.AcquireLease(LeaseRequest{ID: "lease-1", Resource: "repo:repo", Owner: "worker", TTLSeconds: 60})
	if err != nil {
		t.Fatal(err)
	}
	if lease.Fence != 1 || lease.Token == "" {
		t.Fatalf("lease = %+v", lease)
	}
	if _, err := service.ApplySubmission(Submission{
		ID: "sub-lease-mismatch", Repo: "other", LeaseID: "lease-1",
		Revision: Revision{ID: "rev-2", CommitSHA: strings.Repeat("c", 40)},
		Comments: []IncomingComment{{Path: "b.go", Line: 1, IssueType: "style", SuggestedVersion: "v1", Title: "t"}},
	}); !errors.Is(err, ErrLease) {
		t.Fatalf("lease mismatch error = %v, want ErrLease", err)
	}

	action, duplicate, err := service.ApplyAction(Action{ID: "act-resolve", CommentID: commentID, Type: "resolve", Actor: "lin", At: now})
	if err != nil || duplicate {
		t.Fatalf("first action: action=%+v duplicate=%v err=%v", action, duplicate, err)
	}
	_, duplicate, err = service.ApplyAction(Action{ID: "act-resolve", CommentID: commentID, Type: "resolve", Actor: "lin", At: now})
	if err != nil || !duplicate {
		t.Fatalf("replayed action: duplicate=%v err=%v", duplicate, err)
	}
	if _, _, err := service.ApplyAction(Action{ID: "act-reopen", CommentID: commentID, Type: "reopen", Actor: "yu", At: now.Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	updated, err := service.GetComment(commentID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != StatusReopened || len(updated.Actions) != 2 {
		t.Fatalf("comment status=%s actions=%d", updated.Status, len(updated.Actions))
	}
	if _, err := service.ReleaseLease("lease-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.RenewLease("lease-1", 60); !errors.Is(err, ErrLease) {
		t.Fatalf("renew released lease error = %v, want ErrLease", err)
	}
}

func TestStoreAtomicRoundTripAndPrivateMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "snapshot.json")
	store := NewStore(path)
	snapshot := NewSnapshot()
	snapshot.Comments = append(snapshot.Comments, &Comment{ID: "c-1", Status: StatusOpen})
	if err := store.Save(snapshot); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("snapshot mode = %o, want 0600", info.Mode().Perm())
	}
	loaded, err := NewStore(path).Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Comments) != 1 || loaded.Comments[0].ID != "c-1" {
		t.Fatalf("loaded snapshot = %+v", loaded.Comments)
	}
}
