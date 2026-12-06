package review

import (
	"errors"
	"path/filepath"
	"testing"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return NewService(store)
}

func scanOne(t *testing.T, svc *Service, repo string) []Comment {
	t.Helper()
	comments, err := svc.Scan(ScanRequest{
		Repo:  repo,
		File:  "main.go",
		Lines: []string{"package main", "TODO fix this"},
	}, MockReviewer{})
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	return comments
}

func TestShadowUntilEnoughSamples(t *testing.T) {
	svc := newTestService(t)
	rule, err := svc.CreateRule("no-todo", "TODO", "avoid TODO", 2, 3)
	if err != nil {
		t.Fatalf("create rule: %v", err)
	}
	if rule.State != StateShadow {
		t.Fatalf("new rule state = %s, want shadow", rule.State)
	}
	if err := svc.EnableRule(rule.ID); !errors.Is(err, ErrNotEnoughSamples) {
		t.Fatalf("enable with no samples: %v", err)
	}

	comments := scanOne(t, svc, "repo/a")
	if len(comments) != 1 || !comments[0].Shadow {
		t.Fatalf("shadow scan comments = %+v", comments)
	}
	if err := svc.RecordFeedback(comments[0].ID, true); err != nil {
		t.Fatalf("feedback: %v", err)
	}
	if err := svc.EnableRule(rule.ID); !errors.Is(err, ErrNotEnoughSamples) {
		t.Fatalf("enable with 1/2 samples: %v", err)
	}

	more := scanOne(t, svc, "repo/a")
	if err := svc.RecordFeedback(more[0].ID, true); err != nil {
		t.Fatalf("feedback: %v", err)
	}
	if err := svc.EnableRule(rule.ID); err != nil {
		t.Fatalf("enable after enough samples: %v", err)
	}
	got, _ := svc.GetRule(rule.ID)
	if got.State != StateActive {
		t.Fatalf("state = %s, want active", got.State)
	}
	if len(got.History) != 2 {
		t.Fatalf("history entries = %d, want 2", len(got.History))
	}
}

func TestFalsePositiveBudgetSuspendsRule(t *testing.T) {
	svc := newTestService(t)
	rule, _ := svc.CreateRule("no-todo", "TODO", "avoid TODO", 1, 2)
	c := scanOne(t, svc, "repo/a")
	if err := svc.RecordFeedback(c[0].ID, true); err != nil {
		t.Fatal(err)
	}
	if err := svc.EnableRule(rule.ID); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		cs := scanOne(t, svc, "repo/a")
		var open *Comment
		for j := range cs {
			if cs[j].Status == StatusOpen {
				open = &cs[j]
			}
		}
		if open == nil {
			t.Fatalf("round %d: no open comment", i)
		}
		if err := svc.RecordFeedback(open.ID, false); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := svc.GetRule(rule.ID)
	if got.State != StateSuspended {
		t.Fatalf("state = %s, want suspended", got.State)
	}
	if n := len(scanOne(t, svc, "repo/a")); n != 0 {
		t.Fatalf("suspended rule produced %d comments", n)
	}
}

func TestUpdateSchedulesRerunAndRollbackPinsComments(t *testing.T) {
	svc := newTestService(t)
	rule, _ := svc.CreateRule("no-todo", "TODO", "avoid TODO", 1, 5)
	c := scanOne(t, svc, "repo/a")
	if err := svc.RecordFeedback(c[0].ID, true); err != nil {
		t.Fatal(err)
	}
	if err := svc.EnableRule(rule.ID); err != nil {
		t.Fatal(err)
	}
	scanOne(t, svc, "repo/b")

	ver, err := svc.UpdateRule(rule.ID, "FIXME", "avoid FIXME", "broaden")
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if ver.Version != 2 {
		t.Fatalf("version = %d, want 2", ver.Version)
	}
	jobs := svc.RerunJobs()
	if len(jobs) != 1 || jobs[0].Version != 2 {
		t.Fatalf("rerun jobs = %+v", jobs)
	}
	if len(jobs[0].Repos) != 2 || jobs[0].Repos[0] != "repo/a" || jobs[0].Repos[1] != "repo/b" {
		t.Fatalf("rerun repos = %v", jobs[0].Repos)
	}

	rb, err := svc.RollbackRule(rule.ID, 1)
	if err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if rb.Pattern != "TODO" || rb.Version != 3 {
		t.Fatalf("rollback version = %+v", rb)
	}
	got, _ := svc.GetRule(rule.ID)
	if got.CurrentVersion().Pattern != "TODO" {
		t.Fatalf("current pattern = %q, want TODO", got.CurrentVersion().Pattern)
	}
	comments, err := svc.QueryComments(rule.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, cm := range comments {
		if cm.RuleVersion != 1 {
			t.Fatalf("processed comment version = %d, want pinned 1", cm.RuleVersion)
		}
	}
}

func TestQueryRecordsAuditWithEvidenceAndRepos(t *testing.T) {
	svc := newTestService(t)
	rule, _ := svc.CreateRule("no-todo", "TODO", "avoid TODO", 1, 5)
	scanOne(t, svc, "repo/a")
	scanOne(t, svc, "repo/b")

	comments, err := svc.QueryComments(rule.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 2 {
		t.Fatalf("comments = %d, want 2", len(comments))
	}
	audit := svc.AuditLog()
	if len(audit) != 1 {
		t.Fatalf("audit entries = %d, want 1", len(audit))
	}
	entry := audit[0]
	if entry.Evidence == "" || len(entry.AffectedRepos) != 2 {
		t.Fatalf("audit entry = %+v", entry)
	}
}

func TestIgnoreAndFix(t *testing.T) {
	svc := newTestService(t)
	rule, _ := svc.CreateRule("no-todo", "TODO", "avoid TODO", 1, 5)
	cs := scanOne(t, svc, "repo/a")

	if err := svc.IgnoreRule(rule.ID, cs[0].ID, "accepted tech debt"); err != nil {
		t.Fatalf("ignore: %v", err)
	}
	got, _ := svc.GetRule(rule.ID)
	if len(got.Ignores) != 1 || got.Ignores[0].Reason != "accepted tech debt" {
		t.Fatalf("ignores = %+v", got.Ignores)
	}

	more := scanOne(t, svc, "repo/a")
	fix, err := svc.AttachFix(more[0].ID, "-TODO fix this")
	if err != nil {
		t.Fatalf("fix: %v", err)
	}
	if fix.RuleID != rule.ID {
		t.Fatalf("fix rule = %s", fix.RuleID)
	}
	comments, _ := svc.QueryComments(rule.ID, "repo/a")
	var fixed, ignored bool
	for _, cm := range comments {
		fixed = fixed || cm.Status == StatusFixed && cm.FixID == fix.ID
		ignored = ignored || cm.Status == StatusIgnored
	}
	if !fixed || !ignored {
		t.Fatalf("fixed=%v ignored=%v", fixed, ignored)
	}
}
