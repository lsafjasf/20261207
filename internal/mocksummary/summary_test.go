package mocksummary

import (
	"strings"
	"testing"
	"time"

	"commitd/internal/commit"
)

func fixedClock() func() time.Time {
	t := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	return func() time.Time { return t }
}

func TestFetchIsDeterministicAndLocal(t *testing.T) {
	src := NewWithClock(fixedClock())
	first := src.FetchChangeUnits("app")
	second := src.FetchChangeUnits("app")
	if len(first) != len(second) || len(first) == 0 {
		t.Fatalf("deterministic fixture expected, got %d vs %d", len(first), len(second))
	}
	for i := range first {
		if first[i].ID != second[i].ID || first[i].Summary != second[i].Summary {
			t.Fatal("local mock output must be deterministic")
		}
		if !strings.HasPrefix(first[i].Source, "mocksummary://") {
			t.Fatalf("source must identify local mock, got %q", first[i].Source)
		}
	}
}

func TestCandidateNeverClaimsUnknownTestPassed(t *testing.T) {
	src := NewWithClock(fixedClock())
	units := src.FetchChangeUnits("app")
	cand := src.BuildCandidate("cand-1", units)

	var unknown *commit.TestClaim
	for i := range cand.TestClaims {
		if cand.TestClaims[i].TestName == "TestCache" {
			unknown = &cand.TestClaims[i]
		}
	}
	if unknown == nil {
		t.Fatal("fixture must include the never-executed TestCache")
	}
	if unknown.Status != commit.TestUnknown {
		t.Fatalf("unexecuted test must remain unknown, got %s", unknown.Status)
	}
	if !strings.Contains(strings.ToLower(unknown.Evidence), "not executed") {
		t.Fatalf("evidence must state the test was not run, got %q", unknown.Evidence)
	}
	if strings.Contains(strings.ToLower(cand.Body), "testcache: passed") {
		t.Fatal("generated body must never print an unexecuted test as passed")
	}
}

func TestCandidateRecordsRealPassAndFailure(t *testing.T) {
	src := NewWithClock(fixedClock())
	units := src.FetchChangeUnits("app")
	cand := src.BuildCandidate("cand-2", units)

	status := map[string]commit.TestStatus{}
	for _, c := range cand.TestClaims {
		status[c.TestName] = c.Status
	}
	if status["TestLogin"] != commit.TestPassed {
		t.Fatalf("real passed run must be reported as passed, got %s", status["TestLogin"])
	}
	if status["TestSession"] != commit.TestFailed {
		t.Fatalf("real failure must be reported as failed, got %s", status["TestSession"])
	}
}
