package service_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"prefexplain/internal/domain"
	"prefexplain/internal/ranker"
	"prefexplain/internal/snapshot"
)

func TestDisablePrefHikeSnapshotAndDiff(t *testing.T) {
	svc, root := newTestService(t)
	report, err := svc.Disable("t-demo", "pref-hike", "test")
	if err != nil {
		t.Fatalf("disable: %v", err)
	}
	if report.MemoryRevision != 2 || report.PreferenceVersion != 2 {
		t.Fatalf("revisions = memory %d pref %d, want 2/2", report.MemoryRevision, report.PreferenceVersion)
	}
	if report.ChangedCount != 12 {
		t.Fatalf("changed candidates = %d, want 12", report.ChangedCount)
	}

	pref := svc.Preferences("t-demo")
	var hike *domain.Preference
	for i := range pref {
		if pref[i].ID == "pref-hike" {
			hike = &pref[i]
		}
	}
	if hike == nil || hike.Status != domain.StatusDisabled || hike.Version != 2 {
		t.Fatalf("pref-hike state = %+v, want disabled v2", hike)
	}

	entries := append([]domain.DiffEntry(nil), report.Diff...)
	ranker.SortForDisplay(entries)
	wantTop := []struct {
		id                   string
		before, after, delta int
		attr                 []string
	}{
		{"cand-ridge-hike", 2, 8, -6, []string{"pref-hike"}},
		{"cand-lakeside-walk", 1, 4, -3, []string{"pref-hike"}},
		{"cand-budget-market", 5, 3, 2, nil},
		{"cand-climbing-gym", 12, 10, 2, nil},
		{"cand-coffee-shop", 3, 1, 2, nil},
		{"cand-marathon-club", 9, 11, -2, []string{"pref-hike"}},
		{"cand-night-run", 10, 12, -2, []string{"pref-hike"}},
		{"cand-tea-house", 11, 9, 2, nil},
	}
	if len(entries) < 8 {
		t.Fatalf("diff entries = %d", len(entries))
	}
	for i, want := range wantTop {
		got := entries[i]
		if got.CandidateID != want.id || got.BeforeRank != want.before ||
			got.AfterRank != want.after || got.Delta != want.delta ||
			!equalStrings(got.Attribution, want.attr) {
			t.Errorf("diff[%d] = %+v, want %+v", i, got, want)
		}
	}

	snapshotPath := filepath.Join(root, report.SnapshotPath)
	raw, err := os.ReadFile(snapshotPath)
	if err != nil {
		t.Fatalf("snapshot file missing: %v", err)
	}
	var env domain.SnapshotEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("snapshot json: %v", err)
	}
	if env.Event != "preference_disabled" || env.TenantID != "t-demo" {
		t.Fatalf("snapshot envelope event/tenant = %s/%s", env.Event, env.TenantID)
	}
	if env.MemoryVersions["pref-health"] != 1 {
		t.Errorf("disable snapshot health version = %d, want 1", env.MemoryVersions["pref-health"])
	}
	if resultHasFactor(env.Result, "pref-hike") {
		t.Error("disable snapshot still references pref-hike factors")
	}
	if !strings.HasPrefix(filepath.Base(snapshotPath), "snap-20261206t173218z-preference-disabled-pref-hike-") {
		t.Errorf("snapshot filename unexpected: %s", filepath.Base(snapshotPath))
	}
	if len(report.RevisionTrail) != 2 {
		t.Fatalf("trail length = %d, want 2", len(report.RevisionTrail))
	}
}

func TestDeleteHealthInvalidatesReasonsAndClearsFactors(t *testing.T) {
	svc, root := newTestService(t)
	if _, err := svc.Disable("t-demo", "pref-hike", "test"); err != nil {
		t.Fatal(err)
	}
	report, err := svc.Delete("t-demo", "pref-health")
	if err != nil {
		t.Fatalf("delete: %v", err)
	}

	wantIDs := []string{
		"reason:t-demo:pref-health:cand-lakeside-walk",
		"reason:t-demo:pref-health:cand-yoga-studio",
	}
	if len(report.InvalidatedReasons) != 2 {
		t.Fatalf("invalidated reasons = %d, want 2", len(report.InvalidatedReasons))
	}
	for i, wantID := range wantIDs {
		if report.InvalidatedReasons[i].ID != wantID {
			t.Errorf("invalidated[%d] = %s, want %s", i, report.InvalidatedReasons[i].ID, wantID)
		}
		if report.InvalidatedReasons[i].Status != domain.ReasonInvalidated ||
			report.InvalidatedReasons[i].InvalidatedAt == nil {
			t.Errorf("reason %s not synchronously invalidated: %+v", wantID, report.InvalidatedReasons[i])
		}
	}

	activeHealth := svc.Reasons("t-demo", "active")
	for _, reason := range activeHealth {
		if reason.PreferenceID == "pref-health" {
			t.Errorf("active pref-health reason remains: %s", reason.ID)
		}
	}

	if resultHasFactor(report.After, "pref-health") {
		t.Error("post-delete result still has pref-health factors")
	}
	if resultHasFactor(report.After, "pref-hike") {
		t.Error("post-delete result still has pref-hike factors")
	}

	raw, err := os.ReadFile(filepath.Join(root, report.SnapshotPath))
	if err != nil {
		t.Fatal(err)
	}
	var env domain.SnapshotEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	if resultHasFactor(env.Result, "pref-health") ||
		resultHasFactor(env.Result, "pref-hike") {
		t.Error("delete snapshot still references removed/disabled factors")
	}
	if len(env.InvalidatedReasons) != 2 {
		t.Errorf("delete snapshot tombstone reasons = %d, want 2", len(env.InvalidatedReasons))
	}

	files, leaks, err := snapshot.ScanPrivacy(root, svc.PrivacyTokens("t-demo"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Errorf("snapshot files = %d, want 2", len(files))
	}
	if len(leaks) != 0 {
		t.Errorf("privacy leaks: %+v", leaks)
	}
}

func TestTenantBSeesOwnIDsButNotSensitivePlaintext(t *testing.T) {
	svc, _ := newTestService(t)
	prefs := svc.Preferences("t-b")
	ids := map[string]bool{}
	prefJSON, _ := json.Marshal(prefs)
	for _, pref := range prefs {
		ids[pref.ID] = true
		// SensitiveText is json:"-" on the DTO; the serialized preference
		// list must not carry the raw memory even for the owning tenant.
		if pref.Sensitive && strings.Contains(string(prefJSON), pref.SensitiveText) {
			t.Errorf("serialized preference DTO leaks sensitive text for %s", pref.ID)
		}
	}
	if !ids["pref-b-art"] || !ids["pref-b-secret"] {
		t.Fatalf("tenant B preference ids = %v", ids)
	}
	result, err := svc.Results("t-b")
	if err != nil {
		t.Fatal(err)
	}
	resultJSON, _ := json.Marshal(result)
	combined := string(prefJSON) + string(resultJSON)
	for _, forbidden := range svc.PrivacyTokens("t-b") {
		if strings.Contains(combined, forbidden) {
			t.Errorf("tenant B response leaks token %q", forbidden)
		}
	}
}

func TestInvalidStateTransitionsAndUnknownTenant(t *testing.T) {
	svc, _ := newTestService(t)
	if _, err := svc.Results("t-unknown"); err == nil {
		t.Error("unknown tenant results should fail")
	}
	if _, err := svc.Disable("t-demo", "pref-missing", "test"); err == nil {
		t.Error("disabling missing preference should fail")
	}
	if _, err := svc.Disable("t-demo", "pref-hike", "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Disable("t-demo", "pref-hike", "test"); err == nil {
		t.Error("double disable should conflict")
	}
	if _, err := svc.Delete("t-demo", "pref-health"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Delete("t-demo", "pref-health"); err == nil {
		t.Error("double delete should conflict")
	}
}

func resultHasFactor(result *domain.Result, preferenceID string) bool {
	if result == nil {
		return false
	}
	for _, item := range result.Items {
		for _, factor := range item.Explanations {
			if factor.PreferenceID == preferenceID {
				return true
			}
		}
	}
	return false
}
