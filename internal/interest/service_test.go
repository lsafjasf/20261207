package interest

import (
	"errors"
	"testing"
	"time"
)

func newTestService(t *testing.T, clock Clock) (*Service, *FileStore) {
	t.Helper()
	store, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(store, clock)
	if err != nil {
		t.Fatal(err)
	}
	return svc, store
}

func inferOne(t *testing.T, svc *Service, user string) Item {
	t.Helper()
	res, err := svc.Infer(user, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) == 0 {
		t.Fatal("mock source produced no items")
	}
	return res.Items[0]
}

func TestInferStartsUnauthorizedWithFuzzyEvidence(t *testing.T) {
	svc, _ := newTestService(t, SystemClock{})
	res, err := svc.Infer("u1", 1, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 4 {
		t.Fatalf("want 4 items, got %d", len(res.Items))
	}
	for _, item := range res.Items {
		if item.Phase != PhaseInferred {
			t.Fatalf("new item %s must start inferred, got %s", item.ID, item.Phase)
		}
		if len(item.Evidences) != 1 || item.Evidences[0].Confidence >= 0.6 {
			t.Fatalf("evidence must stay fuzzy: %+v", item.Evidences)
		}
	}

	// Deterministic: same user/round reproduces the same evidence.
	// The second call finds the tags already active and dedupes them all.
	again, err := svc.Infer("u1", 1, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Items) != 0 || len(again.Deduped) != 4 {
		t.Fatalf("re-infer should dedupe active tags: %+v", again)
	}
	// Raw mock evidence itself is deterministic per (user, round).
	rawA := MockEvidenceSource{}.Collect("u1", 7, 2)
	rawB := MockEvidenceSource{}.Collect("u1", 7, 2)
	if rawA[0].Signal != rawB[0].Signal || rawA[0].Confidence != rawB[0].Confidence {
		t.Fatal("mock evidence not deterministic for identical input")
	}
}

func TestUnauthorizedTagNeverEntersContext(t *testing.T) {
	svc, _ := newTestService(t, SystemClock{})
	item := inferOne(t, svc, "u1")

	ctx, err := svc.PersonalizationContext("u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(ctx.Tags) != 0 {
		t.Fatalf("inferred tag leaked into context: %v", ctx.Tags)
	}
	if ctx.DeniedCount != 3 {
		t.Fatalf("want 3 logged denials, got %d", ctx.DeniedCount)
	}

	// Authorized but not enabled is still excluded.
	if _, err := svc.Authorize("u1", item.ID, ConsentInput{Purpose: "recommendations"}); err != nil {
		t.Fatal(err)
	}
	ctx, _ = svc.PersonalizationContext("u1")
	if len(ctx.Tags) != 0 {
		t.Fatalf("authorized-only tag leaked into context: %v", ctx.Tags)
	}

	// Explicit enable is the only way into the personalization context.
	if _, err := svc.Enable("u1", item.ID); err != nil {
		t.Fatal(err)
	}
	ctx, _ = svc.PersonalizationContext("u1")
	if len(ctx.Tags) != 1 || ctx.Tags[0] != item.Tag {
		t.Fatalf("enabled tag missing from context: %v", ctx.Tags)
	}
}

func TestStagedTransitionsAreEnforced(t *testing.T) {
	svc, _ := newTestService(t, SystemClock{})
	item := inferOne(t, svc, "u1")

	// Cannot enable before explicit authorization.
	if _, err := svc.Enable("u1", item.ID); !errors.Is(err, ErrPhaseConflict) {
		t.Fatalf("want phase conflict, got %v", err)
	}
	// Authorization requires a stated purpose.
	if _, err := svc.Authorize("u1", item.ID, ConsentInput{}); err == nil {
		t.Fatal("authorization without purpose must be rejected")
	}

	authorized, err := svc.Authorize("u1", item.ID, ConsentInput{Purpose: "feed"})
	if err != nil {
		t.Fatal(err)
	}
	if authorized.Phase != PhaseAuthorized {
		t.Fatalf("got phase %s", authorized.Phase)
	}

	if _, err := svc.Enable("u1", item.ID); err != nil {
		t.Fatal(err)
	}
	disabled, err := svc.Disable("u1", item.ID, "user-pause")
	if err != nil || disabled.Phase != PhaseDisabled {
		t.Fatalf("disable failed: %v", err)
	}
	// Disabled -> enabled resumes without re-authorization.
	if _, err := svc.Enable("u1", item.ID); err != nil {
		t.Fatalf("re-enable failed: %v", err)
	}
}

func TestRevocationStopsTagAndReleasesLeases(t *testing.T) {
	base := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	clock := NewFakeClock(base)
	svc, _ := newTestService(t, clock)

	item := inferOne(t, svc, "u1")
	if _, err := svc.Authorize("u1", item.ID, ConsentInput{Purpose: "feed"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Enable("u1", item.ID); err != nil {
		t.Fatal(err)
	}
	lease, err := svc.AcquireLease("u1", item.ID, "rec-bundle", time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	before := svc.CacheVersion()
	revoked, err := svc.Revoke("u1", item.ID, "changed-mind")
	if err != nil {
		t.Fatal(err)
	}
	if revoked.Phase != PhaseRevoked || revoked.RevokedAt == nil {
		t.Fatalf("revocation state wrong: %+v", revoked)
	}

	// Cache generation bumps synchronously.
	if svc.CacheVersion() != before+1 {
		t.Fatal("cache version must bump on revocation")
	}
	// Context no longer contains the tag.
	ctx, _ := svc.PersonalizationContext("u1")
	if len(ctx.Tags) != 0 {
		t.Fatalf("revoked tag leaked into context: %v", ctx.Tags)
	}
	// The related lease is force-released.
	if active := svc.ActiveLeases("u1"); len(active) != 0 {
		t.Fatalf("revoked item still holds active leases: %+v", active)
	}
	if got := svc.journal.Leases[lease.ID]; !got.Released ||
		got.ReleaseReason != "authorization-revoked" {
		t.Fatalf("lease not released by revocation: %+v", got)
	}
	// Revoked is terminal.
	if _, err := svc.Enable("u1", item.ID); !errors.Is(err, ErrPhaseConflict) {
		t.Fatalf("revoked item must not re-enable, got %v", err)
	}
}

func TestLeaseExpiryAndReconciliation(t *testing.T) {
	base := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	clock := NewFakeClock(base)
	svc, _ := newTestService(t, clock)

	item := inferOne(t, svc, "u1")
	if _, err := svc.Authorize("u1", item.ID, ConsentInput{Purpose: "feed"}); err != nil {
		t.Fatal(err)
	}
	// Lease acquisition is refused without enabled phase.
	if _, err := svc.AcquireLease("u1", item.ID, "x", time.Minute); !errors.Is(err, ErrPhaseConflict) {
		t.Fatalf("want conflict for non-enabled lease, got %v", err)
	}
	if _, err := svc.Enable("u1", item.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AcquireLease("u1", item.ID, "rec", 30*time.Minute); err != nil {
		t.Fatal(err)
	}

	clock.Advance(31 * time.Minute)
	if active := svc.ActiveLeases("u1"); len(active) != 0 {
		t.Fatalf("expired lease still listed: %+v", active)
	}

	if _, err := svc.Revoke("u1", item.ID, ""); err != nil {
		t.Fatal(err)
	}
	report := svc.Reconcile()
	if !report.Healthy {
		t.Fatalf("reconciliation found violations: %v", report.Violations)
	}
	if len(report.RevokedItems) != 1 || len(report.LeakActiveLeases) != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestSnapshotsAndUsageRetainOldValues(t *testing.T) {
	svc, _ := newTestService(t, SystemClock{})
	item := inferOne(t, svc, "u1")
	if _, err := svc.Authorize("u1", item.ID, ConsentInput{Purpose: "feed"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Enable("u1", item.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PersonalizationContext("u1"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Revoke("u1", item.ID, "no-thanks"); err != nil {
		t.Fatal(err)
	}

	snaps := svc.Snapshots("u1")
	if len(snaps) != 3 {
		t.Fatalf("want 3 snapshots, got %d", len(snaps))
	}
	if snaps[0].OldPhase != PhaseInferred || snaps[0].NewPhase != PhaseAuthorized {
		t.Fatalf("first snapshot lost old value: %+v", snaps[0])
	}
	if snaps[2].Action != "revoke" {
		t.Fatalf("last snapshot should be revoke: %+v", snaps[2])
	}
	usage := svc.UsageHistory("u1")
	foundAllowed := false
	for _, rec := range usage {
		if rec.Allowed && rec.Tag == item.Tag {
			foundAllowed = true
		}
	}
	if !foundAllowed {
		t.Fatal("allowed usage record missing")
	}
}

func TestJournalSurvivesRestart(t *testing.T) {
	clock := NewFakeClock(time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC))
	store, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(store, clock)
	if err != nil {
		t.Fatal(err)
	}
	res, err := svc.Infer("u1", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	item := res.Items[0]
	if _, err := svc.Authorize("u1", item.ID, ConsentInput{Purpose: "feed"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Enable("u1", item.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Revoke("u1", item.ID, "test"); err != nil {
		t.Fatal(err)
	}
	if svc.CacheVersion() != 1 {
		t.Fatalf("cache version should be 1 after revoke, got %d", svc.CacheVersion())
	}

	// Reopen the same data directory: snapshots and item phase must reload.
	reloaded, err := NewService(store, clock)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.CacheVersion() != 1 {
		t.Fatalf("cache version must survive restart, got %d", reloaded.CacheVersion())
	}
	items := reloaded.ListItems("u1")
	if len(items) != 1 || items[0].ID != item.ID || items[0].Phase != PhaseRevoked {
		t.Fatalf("state not restored: %+v", items)
	}
	if snaps := reloaded.Snapshots("u1"); len(snaps) != 3 {
		t.Fatalf("snapshots not restored: %d", len(snaps))
	}
}

func TestCrossUserAccessIsDenied(t *testing.T) {
	svc, _ := newTestService(t, SystemClock{})
	item := inferOne(t, svc, "u1")
	if _, err := svc.Authorize("u2", item.ID, ConsentInput{Purpose: "x"}); !errors.Is(err, ErrWrongUser) {
		t.Fatalf("want wrong-user error, got %v", err)
	}
}
