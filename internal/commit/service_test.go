package commit

import (
	"strings"
	"testing"
	"time"

	"commitd/internal/store"
)

// fakeSummarizer is an in-package test double implementing Summarizer,
// avoiding an import cycle with the mocksummary package.
type fakeSummarizer struct {
	now func() time.Time
}

func (f fakeSummarizer) FetchChangeUnits(repo string) []ChangeUnit {
	now := f.now().UTC()
	specs := []struct {
		path, typ, test string
		tasks           []string
		status          TestStatus
	}{
		{"internal/auth/login.go", "modified", "TestLogin", []string{"SEC-12"}, TestPassed},
		{"internal/auth/session.go", "modified", "TestSession", []string{"SEC-12"}, TestFailed},
		{"internal/store/cache.go", "added", "TestCache", []string{"PERF-7"}, TestUnknown},
		{"README.md", "modified", "", []string{"DOC-3"}, TestSkipped},
	}
	out := make([]ChangeUnit, 0, len(specs))
	for i, sp := range specs {
		out = append(out, ChangeUnit{
			ID:         idFor(repo, i),
			Path:       sp.path,
			ChangeType: sp.typ,
			Summary:    sp.typ + " " + sp.path,
			Tasks:      append([]string(nil), sp.tasks...),
			TestName:   sp.test,
			TestStatus: sp.status,
			Source:     "fake://" + repo,
			ObservedAt: now,
		})
	}
	return out
}

func idFor(repo string, i int) string {
	return "cu-" + repo + "-" + string(rune('1'+i))
}

func (f fakeSummarizer) BuildCandidate(id string, units []ChangeUnit) Candidate {
	now := f.now().UTC()
	ids := make([]string, 0, len(units))
	claims := make([]TestClaim, 0, len(units))
	for _, u := range units {
		ids = append(ids, u.ID)
		if u.TestName != "" {
			claims = append(claims, TestClaim{
				TestName: u.TestName, Status: u.TestStatus, Evidence: evidenceFor(u.TestStatus),
			})
		}
	}
	return Candidate{
		ID:          id,
		Summary:     "candidate " + id,
		Body:        "generated body",
		ChangeUnit:  ids,
		TestClaims:  claims,
		GeneratedAt: now,
		Source:      "fake://local",
	}
}

func evidenceFor(status TestStatus) string {
	switch status {
	case TestPassed:
		return "suite executed and passed"
	case TestFailed:
		return "suite executed and failed"
	case TestSkipped:
		return "suite intentionally skipped"
	default:
		return "suite not executed; result unknown"
	}
}

func newTestService(t *testing.T) *Service {
	t.Helper()
	clock := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	ticks := 0
	now := func() time.Time {
		ticks++
		return clock.Add(time.Duration(ticks) * time.Second)
	}
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewServiceWithClock(st, fakeSummarizer{now: now}, now)
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func seedCandidates(t *testing.T, svc *Service) []Candidate {
	t.Helper()
	units, err := svc.RefreshChanges("app")
	if err != nil {
		t.Fatal(err)
	}
	if len(units) < 3 {
		t.Fatalf("mock should provide several change units, got %d", len(units))
	}
	cands, err := svc.GenerateCandidates([][]string{
		{units[0].ID, units[1].ID},
		{units[2].ID, units[3].ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	return cands
}

func TestGeneratedCandidateKeepsUnknownTestUnknown(t *testing.T) {
	svc := newTestService(t)
	units, _ := svc.RefreshChanges("app")

	var unknownUnit *ChangeUnit
	for i := range units {
		if units[i].TestStatus == TestUnknown {
			unknownUnit = &units[i]
			break
		}
	}
	if unknownUnit == nil {
		t.Fatal("fixture must include a never-executed test")
	}

	cands, err := svc.GenerateCandidates([][]string{{unknownUnit.ID}})
	if err != nil {
		t.Fatal(err)
	}
	cand := cands[0]
	for _, claim := range cand.TestClaims {
		if claim.TestName == unknownUnit.TestName {
			if claim.Status != TestUnknown {
				t.Fatalf("unexecuted test must stay unknown, got %s", claim.Status)
			}
		}
		if claim.Status == TestPassed && strings.Contains(claim.Evidence, "unknown") {
			t.Fatal("passed claim cannot be built from unknown evidence")
		}
	}
}

func TestValidateCandidateRejectsFakePass(t *testing.T) {
	bad := Candidate{TestClaims: []TestClaim{{
		TestName: "TestNeverRun", Status: TestPassed, Evidence: "suite not executed; result unknown",
	}}}
	if err := ValidateCandidate(bad); err == nil {
		t.Fatal("candidate marking an unknown test as passed must be rejected")
	}
	good := Candidate{TestClaims: []TestClaim{{
		TestName: "TestRun", Status: TestPassed, Evidence: "suite executed and passed",
	}}}
	if err := ValidateCandidate(good); err != nil {
		t.Fatalf("real pass should validate: %v", err)
	}
}

func TestRefreshChangesReflectsRealMixedStatuses(t *testing.T) {
	svc := newTestService(t)
	units, _ := svc.RefreshChanges("app")
	seen := map[TestStatus]bool{}
	for _, u := range units {
		seen[u.TestStatus] = true
		if u.Source == "" {
			t.Fatal("change unit must record its local mock source")
		}
	}
	for _, want := range []TestStatus{TestPassed, TestFailed, TestUnknown} {
		if !seen[want] {
			t.Fatalf("fixture should expose %s evidence", want)
		}
	}
}
