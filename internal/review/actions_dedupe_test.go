package review

import (
	"testing"
	"time"
)

func TestSemanticDuplicateActionsAreMergedButNewTransitionsAreKept(t *testing.T) {
	service := newTestService(t)
	now := time.Date(2026, 12, 7, 2, 0, 0, 0, time.FixedZone("CST", 8*3600))
	report, err := service.ApplySubmission(Submission{
		ID: "sub-actions-semantic", Repo: "repo", SubmittedAt: now,
		Revision: Revision{ID: "rev", CommitSHA: "dddddddddddddddddddddddddddddddddddddddd"},
		Comments: []IncomingComment{{Path: "a.go", Line: 1, IssueType: "bug", SuggestedVersion: "v1", Title: "t"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	id := report.Comments[0].ID

	first, duplicate, err := service.ApplyAction(Action{ID: "assign-1", CommentID: id, Type: "assign", Actor: "a", Assignee: "chen", At: now})
	if err != nil || duplicate || first.Assignee != "chen" {
		t.Fatalf("first assign: %+v duplicate=%v err=%v", first, duplicate, err)
	}
	second, duplicate, err := service.ApplyAction(Action{ID: "assign-2", CommentID: id, Type: "assign", Actor: "b", Assignee: "chen", At: now.Add(time.Minute)})
	if err != nil || !duplicate || second.Assignee != "chen" {
		t.Fatalf("semantic duplicate assign: %+v duplicate=%v err=%v", second, duplicate, err)
	}
	comment, err := service.GetComment(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(comment.Actions) != 1 || comment.Actions[0].DuplicateOccurrences != 1 {
		t.Fatalf("actions = %+v", comment.Actions)
	}

	if _, _, err := service.ApplyAction(Action{ID: "resolve-1", CommentID: id, Type: "resolve", Actor: "a", At: now.Add(2 * time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.ApplyAction(Action{ID: "reopen-1", CommentID: id, Type: "reopen", Actor: "b", At: now.Add(3 * time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if _, duplicate, err := service.ApplyAction(Action{ID: "resolve-2", CommentID: id, Type: "resolve", Actor: "c", At: now.Add(4 * time.Minute)}); err != nil || duplicate {
		t.Fatalf("resolve after reopen should be a new transition: duplicate=%v err=%v", duplicate, err)
	}
	comment, err = service.GetComment(id)
	if err != nil {
		t.Fatal(err)
	}
	if comment.Status != StatusResolved || len(comment.Actions) != 4 {
		t.Fatalf("status=%s actions=%d, want resolved and 4 records", comment.Status, len(comment.Actions))
	}
}
