package ownership

import (
	"testing"
	"time"
)

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func testContribs() []Contribution {
	return []Contribution{
		{Path: "internal/billing", User: "carol", Commits: 30, LastCommitAt: time.Date(2026, 10, 25, 9, 0, 0, 0, time.UTC)},
		{Path: "internal/billing", User: "dave", Commits: 26, LastCommitAt: time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)},
		{Path: "internal/billing/invoice", User: "dave", Commits: 20, LastCommitAt: time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)},
		{Path: "internal/billing/invoice", User: "carol", Commits: 9, LastCommitAt: time.Date(2026, 7, 1, 9, 0, 0, 0, time.UTC)},
	}
}

func testRoles() []RoleAssignment {
	return []RoleAssignment{
		{User: "carol", Role: "tech_lead", EffectiveFrom: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), Version: 2},
		{User: "dave", Role: "maintainer", EffectiveFrom: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Version: 1},
		{User: "dave", Role: "former_owner", EffectiveFrom: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), Version: 3},
	}
}

func TestScore_DemotesFormerOwner(t *testing.T) {
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	scorer := NewScorer(testRoles(), nil, fixedClock{now})
	cands := scorer.Score(testContribs(), "internal/billing")
	if len(cands) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(cands))
	}
	var dave *Candidate
	for i := range cands {
		if cands[i].User == "dave" {
			dave = &cands[i]
		}
	}
	if dave == nil {
		t.Fatal("dave missing from candidates")
	}
	if !dave.Demoted {
		t.Errorf("dave should be demoted after org change")
	}
	wantRole := round3(0.3 * DemotionFactor)
	if dave.RoleScore != wantRole {
		t.Errorf("demoted role score = %v, want %v", dave.RoleScore, wantRole)
	}
	if dave.RoleVersion != 3 {
		t.Errorf("role version = %d, want 3", dave.RoleVersion)
	}
}

func TestScore_RetentionOnlyWhenVerified(t *testing.T) {
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	verifs := []Verification{
		{User: "carol", VerifiedAt: time.Date(2026, 10, 30, 10, 0, 0, 0, time.UTC), Snapshots: 4},
	}
	scorer := NewScorer(testRoles(), verifs, fixedClock{now})
	cands := scorer.Score(testContribs(), "internal/billing")
	for _, c := range cands {
		switch c.User {
		case "carol":
			if c.Retention == nil || !c.HasVerification {
				t.Errorf("carol should have retention confidence")
			} else if *c.Retention <= 0 || *c.Retention > 1 {
				t.Errorf("retention out of range: %v", *c.Retention)
			}
		case "dave":
			if c.Retention != nil || c.HasVerification {
				t.Errorf("dave has no verification record, must omit retention")
			}
		}
	}
}

func TestScore_UsesLatestEffectiveRoleVersion(t *testing.T) {
	now := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	scorer := NewScorer(testRoles(), nil, fixedClock{now})
	role, ok := scorer.effectiveRole("dave", now)
	if !ok || role.Role != "maintainer" || role.Version != 1 {
		t.Fatalf("expected v1 maintainer before Nov, got %+v ok=%v", role, ok)
	}
}
