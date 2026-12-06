package graph

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"reviewbatch/internal/domain"
	"reviewbatch/internal/mock"
	"reviewbatch/internal/store"
)

type fixture struct {
	svc *Service
	mp  *mock.Provider
	dir string
}

func newFixture(t *testing.T, merger MergeFunc) *fixture {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "archive")
	ar, err := store.New(dir)
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	mp := mock.NewProvider()
	svc, err := New(ar, mp, merger)
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	svc.WithClock(func() time.Time { return time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC) })
	return &fixture{svc: svc, mp: mp, dir: dir}
}

func seedChain(t *testing.T, f *fixture) {
	f.mp.Add(mock.MockCommit{SHA: "a1", Title: "Add API", Files: []string{"api.go"}, Interface: "billing", Version: "v2"})
	f.mp.Add(mock.MockCommit{SHA: "a2", Title: "Extend API", ParentSHAs: []string{"a1"}, Files: []string{"api.go", "handler.go"}, Interface: "billing", Version: "v2"})
	f.mp.Add(mock.MockCommit{SHA: "b1", Title: "Metrics", Files: []string{"metrics.go"}, Interface: "billing", Version: "v2"})
	f.mp.Add(mock.MockCommit{SHA: "c1", Title: "Legacy fix", Files: []string{"legacy.go"}, Interface: "billing", Version: "v1"})
	for _, sha := range []string{"a1", "a2", "b1", "c1"} {
		if _, err := f.svc.Register(sha, "test"); err != nil {
			t.Fatalf("register %s: %v", sha, err)
		}
	}
}

func TestRegisterAssignsRunningNumbersAndParents(t *testing.T) {
	f := newFixture(t, nil)
	seedChain(t, f)
	commits := f.svc.State().Commits
	if commits[1].SHA != "a1" || commits[2].SHA != "a2" {
		t.Fatalf("running numbers not assigned in order: %+v", commits)
	}
	if len(commits[2].ParentIDs) != 1 || commits[2].ParentIDs[0] != 1 {
		t.Fatalf("parent link not resolved: %+v", commits[2].ParentIDs)
	}
	if commits[1].PatchID == "" {
		t.Fatal("patch id missing")
	}
}

func TestWithdrawInvalidatesSuccessorReviews(t *testing.T) {
	f := newFixture(t, nil)
	seedChain(t, f)
	reviews, err := f.svc.PlanReviews()
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if len(reviews) != 3 {
		t.Fatalf("expected 3 independent reviews (a-chain, b1, v1), got %d", len(reviews))
	}

	if err := f.svc.Withdraw(1, "operator"); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	if f.svc.State().Commits[1].Status != domain.StatusWithdrawn {
		t.Fatal("root not withdrawn")
	}
	if f.svc.State().Commits[2].Status != domain.StatusInvalidated ||
		f.svc.State().Commits[2].InvalidatedBy != 1 {
		t.Fatalf("successor not invalidated: %+v", f.svc.State().Commits[2])
	}
	for _, review := range f.svc.Reviews() {
		for _, cid := range review.CommitIDs {
			if cid == 2 && review.Status != domain.ReviewInvalid {
				t.Fatalf("successor review not invalid: %+v", review)
			}
		}
	}
	if len(f.svc.State().Adjustments) == 0 {
		t.Fatal("withdrawal not archived")
	}
}

func TestRebaseReidentifiesByPatchIDAndRewiresChildren(t *testing.T) {
	f := newFixture(t, nil)
	seedChain(t, f)
	newSHA, _, err := f.mp.Rebase("a1", "")
	if err != nil {
		t.Fatalf("mock rebase: %v", err)
	}
	replacement, err := f.svc.Rebase(1, newSHA, "", "operator")
	if err != nil {
		t.Fatalf("rebase: %v", err)
	}
	old := f.svc.State().Commits[1]
	if old.Status != domain.StatusRebased || old.ReplacedBy != replacement.ID {
		t.Fatalf("old node not marked rebased: %+v", old)
	}
	if replacement.PatchID != old.PatchID || replacement.SHA == old.SHA {
		t.Fatal("rebased node not re-identified by patch id with new sha")
	}
	child := f.svc.State().Commits[2]
	if len(child.ParentIDs) != 1 || child.ParentIDs[0] != replacement.ID {
		t.Fatalf("child not rewired to replacement: %+v", child.ParentIDs)
	}
	// Running numbers keep growing; number 1 is never reused.
	if replacement.ID == 1 || f.svc.State().Counters.Commit != 5 {
		t.Fatalf("unexpected counter after rebase: %+v", f.svc.State().Counters)
	}
}

func TestReviewsSplitByVersionAndOverlap(t *testing.T) {
	f := newFixture(t, nil)
	seedChain(t, f)
	reviews, _ := f.svc.PlanReviews()
	byVersion := map[string]int{}
	for _, review := range reviews {
		byVersion[review.Version]++
		if !review.Independent {
			t.Fatalf("fresh review should be independently mergeable: %+v", review)
		}
	}
	if byVersion["v1"] != 1 || byVersion["v2"] != 2 {
		t.Fatalf("version partition wrong: %+v", byVersion)
	}

	// a1/a2 share api.go so they must stay in one review; b1 is disjoint.
	var chain *domain.Review
	for _, review := range reviews {
		if review.Version == "v2" && len(review.CommitIDs) == 2 {
			chain = review
		}
	}
	if chain == nil {
		t.Fatal("overlapping commits were not kept in the same review")
	}
	if files := f.mp.Overlap("a1", "a2"); len(files) != 1 || files[0] != "api.go" {
		t.Fatalf("overlap detection wrong: %v", files)
	}
}

func TestMergeFailureRollsBackOnlyCurrentCommit(t *testing.T) {
	failAt := 2
	f := newFixture(t, func(_ int, node *domain.CommitNode) error {
		if node.ID == failAt {
			return errors.New("simulated conflict")
		}
		return nil
	})
	seedChain(t, f)
	if _, err := f.svc.PlanReviews(); err != nil {
		t.Fatalf("plan: %v", err)
	}
	batch, err := f.svc.CreateBatch("billing", "v2")
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}

	_, mergeErr := f.svc.MergeBatch(batch.Number, "ci")
	if mergeErr == nil {
		t.Fatal("expected merge failure")
	}
	reloaded, _ := f.svc.Batch(batch.Number)
	if reloaded.Status != domain.BatchFailed || reloaded.FailedCommit != failAt {
		t.Fatalf("batch state wrong: %+v", reloaded)
	}
	// Earlier commit merged; failed commit restored; later commits untouched.
	if f.svc.State().Commits[1].Status != domain.StatusMerged {
		t.Fatal("already applied commit was not retained")
	}
	if f.svc.State().Commits[failAt].Status != domain.StatusActive {
		t.Fatalf("failed commit not rolled back to active: %+v", f.svc.State().Commits[failAt])
	}
	if f.svc.State().Commits[3].Status != domain.StatusActive {
		t.Fatal("later commit should remain untouched")
	}
	if len(reloaded.Applied) != 1 || reloaded.Applied[0] != 1 {
		t.Fatalf("applied history wrong: %v", reloaded.Applied)
	}
	if len(f.svc.State().Rollbacks) != 1 {
		t.Fatal("rollback point not archived")
	}

	// Retry after the conflict clears: only the remaining commits run.
	f.svc.merger = defaultMerger
	completed, err := f.svc.MergeBatch(batch.Number, "ci")
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	if completed.Status != domain.BatchCompleted || len(completed.Applied) != 3 {
		t.Fatalf("retry did not finish the retained batch: %+v", completed)
	}
}

func TestStateReloadsFromJSONArchive(t *testing.T) {
	f := newFixture(t, nil)
	seedChain(t, f)
	if _, err := f.svc.PlanReviews(); err != nil {
		t.Fatalf("plan: %v", err)
	}
	reloaded, err := New(f.svc.store, f.mp, nil)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if len(reloaded.State().Commits) != 4 || len(reloaded.State().Reviews) != 3 {
		t.Fatalf("archive reload lost data: %+v", reloaded.State().Counters)
	}
	if reloaded.State().Counters.Commit != 4 {
		t.Fatal("counter not persisted")
	}
}
