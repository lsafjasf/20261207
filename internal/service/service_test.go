package service_test

import (
	"strings"
	"testing"

	"changenotes/internal/domain"
	"changenotes/internal/seed"
	"changenotes/internal/service"
	"changenotes/internal/store"
)

const testRelease = "v2.4.0"

func newSeededService(t *testing.T) (*service.Service, *store.Store) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if err := seed.Load(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return service.New(st), st
}

func paragraphState(t *testing.T, svc *service.Service, id string) string {
	t.Helper()
	view, err := svc.GetRelease(testRelease)
	if err != nil {
		t.Fatalf("get release: %v", err)
	}
	for _, p := range view.Paragraphs {
		if p.ID == id {
			return p.State
		}
	}
	t.Fatalf("paragraph %s not found", id)
	return ""
}

func TestRecoverBuildsVersionScopedFactChain(t *testing.T) {
	svc, _ := newSeededService(t)
	res, err := svc.Recover(testRelease, "tester")
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	if res.Created != 7 {
		t.Fatalf("created=%d want 7", res.Created)
	}
	if res.SourceCounts["commits"] != 4 || res.SourceCounts["incidents"] != 2 || res.SourceCounts["rollbacks"] != 1 {
		t.Fatalf("source counts wrong: %v", res.SourceCounts)
	}
	foundOld := false
	for _, ex := range res.ExcludedOtherVersion {
		if strings.Contains(ex, "INC-1001") {
			foundOld = true
		}
	}
	if !foundOld {
		t.Fatalf("old incident should be reported as excluded: %v", res.ExcludedOtherVersion)
	}
	view, err := svc.GetRelease(testRelease)
	if err != nil {
		t.Fatal(err)
	}
	if view.Stage != domain.StageRecovered {
		t.Fatalf("stage=%s want recovered", view.Stage)
	}
	wantOrder := []string{
		"P-commit-C-2402", "P-commit-C-2401", "P-commit-C-2403", "P-commit-C-2400",
		"P-incident-INC-2041", "P-incident-INC-2042", "P-rollback-RB-2041",
	}
	if len(view.Paragraphs) != len(wantOrder) {
		t.Fatalf("paragraphs=%d want %d", len(view.Paragraphs), len(wantOrder))
	}
	for i, want := range wantOrder {
		if view.Paragraphs[i].ID != want {
			t.Fatalf("order[%d]=%s want %s (full=%v)", i, view.Paragraphs[i].ID, want, paragraphIDs(view.Paragraphs))
		}
		for _, ref := range view.Paragraphs[i].SourceRefs {
			if ref.ID == "INC-1001" || ref.ID == "C-1901" || ref.ID == "RB-1001" {
				t.Fatalf("new release paragraph references old v1.9.0 source %s", refKey(ref))
			}
		}
	}

	// Re-running recovery is idempotent and preserves review state.
	if _, err := svc.ReviewParagraph(testRelease, "P-rollback-RB-2041", "approve", "t", "ok"); err != nil {
		t.Fatal(err)
	}
	res2, err := svc.Recover(testRelease, "tester")
	if err != nil {
		t.Fatal(err)
	}
	if res2.Created != 0 || res2.Refreshed != 7 {
		t.Fatalf("second recover created=%d refreshed=%d want 0/7", res2.Created, res2.Refreshed)
	}
	if got := paragraphState(t, svc, "P-rollback-RB-2041"); got != domain.StateApproved {
		t.Fatalf("review state lost after re-recover: %s", got)
	}
}

func paragraphIDs(ps []*domain.Paragraph) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.ID
	}
	return out
}

func refKey(r domain.SourceRef) string { return r.Kind + ":" + r.ID }

func TestStartReviewRequiresRecovery(t *testing.T) {
	svc, _ := newSeededService(t)
	if _, err := svc.StartReview(testRelease, "t"); err == nil {
		t.Fatal("expected conflict when reviewing before recovery")
	}
}

func TestReorderValidatesAndPersists(t *testing.T) {
	svc, _ := newSeededService(t)
	if _, err := svc.Recover(testRelease, "t"); err != nil {
		t.Fatal(err)
	}
	custom := []string{
		"P-rollback-RB-2041", "P-incident-INC-2041", "P-commit-C-2400",
		"P-commit-C-2401", "P-commit-C-2402", "P-commit-C-2403",
	}
	view, err := svc.Reorder(testRelease, custom, "op")
	if err != nil {
		t.Fatalf("reorder: %v", err)
	}
	if got := paragraphIDs(view.Paragraphs)[:6]; !equalStringSlice(got, custom) {
		t.Fatalf("order not applied: %v", got)
	}
	if view.Stage != domain.StageOrdered {
		t.Fatalf("stage=%s want ordered", view.Stage)
	}
	if _, err := svc.Reorder(testRelease, []string{"P-unknown"}, "op"); err == nil {
		t.Fatal("expected 404 for unknown paragraph")
	}
	if _, err := svc.Reorder(testRelease, []string{"P-commit-C-2401", "P-commit-C-2401"}, "op"); err == nil {
		t.Fatal("expected validation error for duplicate ids")
	}
}

func equalStringSlice(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
