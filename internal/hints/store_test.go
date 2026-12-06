package hints

import (
	"errors"
	"path/filepath"
	"testing"

	"visualhintwatch/internal/review"
)

func newTestStore(t *testing.T, failHint string) *Store {
	t.Helper()
	svc := NewMockDescriptionService(failHint)
	store := NewStore("console-home", "v1", "v2", svc)
	SeedHints(store, "v1")
	return store
}

func TestMarkStaleOnlyAffectsActiveHints(t *testing.T) {
	store := newTestStore(t, "")
	store.MarkStale("status-badge", "color")

	var badge *review.HintState
	snap := store.Snapshot()
	for i := range snap {
		if snap[i].ID == "hint-status-badge" {
			badge = &snap[i]
		}
	}
	if badge == nil || badge.Status != review.StatusStale {
		t.Fatalf("badge status = %v, want stale", badge)
	}
	if len(badge.History) != 1 || badge.History[0].Action != "detected_stale" {
		t.Fatalf("unexpected history: %+v", badge.History)
	}

	// 已进入非 active 状态的提示不应被重复标记。
	store.MarkStale("status-badge", "color")
	if got := len(store.Snapshot()[1].History); got != 1 {
		t.Fatalf("history length = %d, want 1", got)
	}
}

func TestIgnoreRequiresReasonAndReviewer(t *testing.T) {
	store := newTestStore(t, "")

	if _, err := store.Ignore(RoleViewer, IgnoreRequest{HintID: "hint-footer", Reason: "x"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("viewer ignore err = %v, want ErrForbidden", err)
	}
	if _, err := store.Ignore(RoleReviewer, IgnoreRequest{HintID: "hint-footer"}); err == nil {
		t.Fatal("empty reason should be rejected")
	}

	decision, err := store.Ignore(RoleReviewer, IgnoreRequest{
		HintID: "hint-footer",
		Actor:  "tester",
		Reason: "人工确认无实际影响",
	})
	if err != nil {
		t.Fatalf("ignore: %v", err)
	}
	if !decision.OldDescriptionVerified || decision.Outcome != review.OutcomeIgnored {
		t.Fatalf("unexpected decision: %+v", decision)
	}
}

func TestUpdateFailureKeepsOldHintAndMarksExpired(t *testing.T) {
	store := newTestStore(t, "hint-cta-primary")
	store.MarkStale("cta-primary", "both")

	oldDesc := findHint(t, store, "hint-cta-primary").Description

	decision, err := store.Update(RoleReviewer, UpdateRequest{
		HintID:         "hint-cta-primary",
		Actor:          "tester",
		NewDescription: "青绿色按钮",
	})
	if err != nil {
		t.Fatalf("update failure is a recorded decision, got err %v", err)
	}
	if decision.Outcome != review.OutcomeUpdateFailedKeptOld || decision.StatusAfter != review.StatusExpired {
		t.Fatalf("unexpected decision: %+v", decision)
	}

	after := findHint(t, store, "hint-cta-primary")
	if after.Description != oldDesc {
		t.Fatal("old description must be preserved on update failure")
	}
	if after.Status != review.StatusExpired || after.VersionBound != "v1" {
		t.Fatalf("hint should be expired on old version, got %+v", after)
	}
}

func findHint(t *testing.T, store *Store, id string) review.HintState {
	t.Helper()
	for _, h := range store.Snapshot() {
		if h.ID == id {
			return h
		}
	}
	t.Fatalf("hint %s not found", id)
	return review.HintState{}
}

func TestSuccessfulUpdateRebindsVersion(t *testing.T) {
	store := newTestStore(t, "")
	store.MarkStale("hero-title", "structure")

	decision, err := store.Update(RoleAdmin, UpdateRequest{
		HintID:         "hint-hero-title",
		Actor:          "tester",
		NewDescription: "更新后的标题说明",
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if decision.Outcome != review.OutcomeUpdated {
		t.Fatalf("outcome = %s, want updated", decision.Outcome)
	}

	var hero *review.HintState
	snap := store.Snapshot()
	for i := range snap {
		if snap[i].ID == "hint-hero-title" {
			hero = &snap[i]
		}
	}
	if hero.Description != "更新后的标题说明" || hero.VersionBound != "v2" || hero.Status != review.StatusUpdated {
		t.Fatalf("hero not updated correctly: %+v", hero)
	}
}

func TestExportWritesReviewFile(t *testing.T) {
	store := newTestStore(t, "hint-cta-primary")
	store.MarkStale("cta-primary", "both")
	_, _ = store.Update(RoleReviewer, UpdateRequest{
		HintID:         "hint-cta-primary",
		Actor:          "tester",
		NewDescription: "x",
	})

	path := filepath.Join(t.TempDir(), "nested", "review.json")
	if err := store.Export(RoleViewer, path); err != nil {
		t.Fatalf("export: %v", err)
	}
	file := store.BuildFile()
	if file.Schema != "visual-hint-review/v1" || file.DecisionCount != 1 {
		t.Fatalf("unexpected review file: %+v", file)
	}
	if err := store.Export(Role("guest"), path); !errors.Is(err, ErrForbidden) {
		t.Fatalf("guest export err = %v, want ErrForbidden", err)
	}
}
