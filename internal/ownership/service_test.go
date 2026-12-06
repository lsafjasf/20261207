package ownership

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

type mutableClock struct{ t time.Time }

func (c *mutableClock) Now() time.Time { return c.t }

func writeMock(t *testing.T, dir string) {
	t.Helper()
	must := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	must("contributions.json", `[
		{"path":"svc/api","user":"alice","commits":20,"lastCommitAt":"2026-11-01T09:00:00Z"},
		{"path":"svc/api","user":"bob","commits":15,"lastCommitAt":"2026-08-01T09:00:00Z"},
		{"path":"svc/api/v2","user":"bob","commits":10,"lastCommitAt":"2026-09-01T09:00:00Z"}
	]`)
	must("roles.json", `[
		{"user":"alice","role":"tech_lead","effectiveFrom":"2026-01-01T00:00:00Z","version":1},
		{"user":"bob","role":"maintainer","effectiveFrom":"2026-01-01T00:00:00Z","version":1},
		{"user":"bob","role":"former_owner","effectiveFrom":"2026-10-01T00:00:00Z","version":3}
	]`)
	must("verification.json", `[
		{"user":"alice","verifiedAt":"2026-11-20T10:00:00Z","snapshots":6}
	]`)
}

func newTestService(t *testing.T, clock *mutableClock) *Service {
	t.Helper()
	mockDir := t.TempDir()
	dataDir := t.TempDir()
	writeMock(t, mockDir)
	return NewService(mockDir, dataDir, clock)
}

func TestOverrideLifecycle_ExpiryRecomputeSnapshot(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	clock := &mutableClock{t: start}
	svc := newTestService(t, clock)

	ov, err := svc.AddOverride("svc/api", "bob", "lead", "manual", 48*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if ov.Version != 1 || ov.Status != "active" {
		t.Fatalf("unexpected override: %+v", ov)
	}

	resp, err := svc.EffectiveOwner("svc/api")
	if err != nil {
		t.Fatal(err)
	}
	if resp["source"] != "override" || resp["owner"] != "bob" {
		t.Fatalf("override should take effect: %+v", resp)
	}

	if _, err := svc.RecomputeExpired("svc/api"); err == nil {
		t.Fatal("recompute must fail while override is active")
	}

	clock.t = start.Add(72 * time.Hour)
	resp2, err := svc.EffectiveOwner("svc/api")
	if err != nil {
		t.Fatal(err)
	}
	if resp2["source"] != "computed" || resp2["needsReview"] != true {
		t.Fatalf("expired override needs review flag: %+v", resp2)
	}

	snap, err := svc.RecomputeExpired("svc/api")
	if err != nil {
		t.Fatal(err)
	}
	if snap.ExpiredUser != "bob" || snap.Version != 1 {
		t.Fatalf("bad snapshot metadata: %+v", snap)
	}
	if len(snap.Diffs) == 0 || len(snap.Before) == 0 || len(snap.After) == 0 {
		t.Fatalf("snapshot must keep before/after and diffs: %+v", snap)
	}
	if snap.Threshold != DefaultReviewThreshold {
		t.Errorf("threshold = %v", snap.Threshold)
	}

	loaded, err := svc.Snapshot(snap.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Path != snap.Path {
		t.Fatalf("persisted snapshot mismatch")
	}
	all, err := svc.Snapshots()
	if err != nil || len(all) != 1 {
		t.Fatalf("snapshots list = %d err=%v", len(all), err)
	}

	ovs, version, err := svc.ListOverrides()
	if err != nil {
		t.Fatal(err)
	}
	if version != 1 || ovs[0].Status != "expired" {
		t.Fatalf("override should be expired, got %+v version=%d", ovs, version)
	}
	if _, err := os.Stat(filepath.Join(svc.store.dir, "overrides.v1.json")); err != nil {
		t.Fatalf("version archive missing: %v", err)
	}
}

func TestReview_RenewAndReject(t *testing.T) {
	clock := &mutableClock{t: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}
	svc := newTestService(t, clock)
	if _, err := svc.AddOverride("svc/api", "bob", "lead", "x", time.Hour); err != nil {
		t.Fatal(err)
	}
	clock.t = clock.t.Add(2 * time.Hour)
	if _, err := svc.RecomputeExpired("svc/api"); err != nil {
		t.Fatal(err)
	}

	renewed, err := svc.Review("svc/api", "renew", "still valid", "2027-01-01T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	if renewed.Status != "active" || renewed.ReviewNote != "still valid" {
		t.Fatalf("renew failed: %+v", renewed)
	}

	clock.t = renewed.ExpiresAt.Add(time.Hour)
	if _, err := svc.RecomputeExpired("svc/api"); err != nil {
		t.Fatal(err)
	}
	rejected, err := svc.Review("svc/api", "reject", "hand back", "")
	if err != nil {
		t.Fatal(err)
	}
	if rejected.Status != "rejected" {
		t.Fatalf("reject failed: %+v", rejected)
	}
}

func TestBuildDiffs_DetectsOwnerChange(t *testing.T) {
	before := []Candidate{
		{User: "alice", Score: 0.8},
		{User: "bob", Score: 0.4},
	}
	after := []Candidate{
		{User: "bob", Score: 0.7},
		{User: "alice", Score: 0.2},
	}
	diffs, maxDelta := buildDiffs(before, after)
	if round3(maxDelta) != 0.6 {
		t.Errorf("maxDelta = %v, want 0.6", round3(maxDelta))
	}
	if len(diffs) != 2 {
		t.Fatalf("diffs = %d", len(diffs))
	}
}
