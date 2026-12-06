// Package mocksummary produces change summaries and message candidates
// entirely locally and deterministically. It performs no external calls.
// Test outcomes are taken from observed evidence only: a suite that was
// never run stays "unknown" and is never promoted to "passed".
package mocksummary

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"commitd/internal/commit"
)

// Source is the local stand-in for a change-analysis backend.
type Source struct {
	now func() time.Time
}

func New() *Source { return &Source{now: time.Now} }

// NewWithClock allows tests to fix the clock.
func NewWithClock(now func() time.Time) *Source { return &Source{now: now} }

// ChangeSummary is the raw, observed input for one repository change.
type ChangeSummary struct {
	Repo       string
	Path       string
	ChangeType string
	Tasks      []string
	TestName   string
	TestStatus commit.TestStatus
}

// fixture is the deterministic local dataset. It deliberately includes a
// suite that was never executed so generated text must keep it unknown.
var fixture = []ChangeSummary{
	{Repo: "app", Path: "internal/auth/login.go", ChangeType: "modified", Tasks: []string{"SEC-12"}, TestName: "TestLogin", TestStatus: commit.TestPassed},
	{Repo: "app", Path: "internal/auth/session.go", ChangeType: "modified", Tasks: []string{"SEC-12"}, TestName: "TestSession", TestStatus: commit.TestFailed},
	{Repo: "app", Path: "internal/store/cache.go", ChangeType: "added", Tasks: []string{"PERF-7"}, TestName: "TestCache", TestStatus: commit.TestUnknown},
	{Repo: "app", Path: "README.md", ChangeType: "modified", Tasks: []string{"DOC-3"}, TestStatus: commit.TestSkipped},
}

// FetchChangeUnits returns the local mock change units for a repo.
func (s *Source) FetchChangeUnits(repo string) []commit.ChangeUnit {
	now := s.now().UTC()
	out := make([]commit.ChangeUnit, 0, len(fixture))
	for i, f := range fixture {
		status := f.TestStatus
		if !status.Valid() {
			status = commit.TestUnknown
		}
		out = append(out, commit.ChangeUnit{
			ID:         fmt.Sprintf("cu-%s-%02d", repo, i+1),
			Path:       f.Path,
			ChangeType: f.ChangeType,
			Summary:    s.describe(f),
			Tasks:      append([]string(nil), f.Tasks...),
			TestName:   f.TestName,
			TestStatus: status,
			Source:     "mocksummary://local/" + repo,
			ObservedAt: now,
		})
	}
	return out
}

func (s *Source) describe(f ChangeSummary) string {
	return fmt.Sprintf("%s %s (local mock; test %s=%s)",
		f.ChangeType, f.Path, f.TestName, f.TestStatus)
}

// BuildCandidate turns selected change units into a message candidate.
// It reports test statuses factually. Unknown tests are described as not
// executed, never as passing, so generated text cannot overstate results.
func (s *Source) BuildCandidate(id string, units []commit.ChangeUnit) commit.Candidate {
	now := s.now().UTC()
	paths := make([]string, 0, len(units))
	claims := make([]commit.TestClaim, 0, len(units))
	sources := map[string]bool{}
	unitIDs := make([]string, 0, len(units))

	for _, u := range units {
		paths = append(paths, u.Path)
		unitIDs = append(unitIDs, u.ID)
		sources[u.Source] = true
		if u.TestName != "" {
			claims = append(claims, TestClaimOf(u))
		}
	}
	sort.Strings(paths)

	summary := fmt.Sprintf("update %d file(s): %s", len(paths), strings.Join(paths, ", "))
	body := s.renderBody(units, claims)

	return commit.Candidate{
		ID:          id,
		Summary:     summary,
		Body:        body,
		ChangeUnit:  unitIDs,
		TestClaims:  claims,
		GeneratedAt: now,
		Source:      firstSource(sources),
	}
}

// TestClaimOf maps one unit's evidence into a factual test claim.
func TestClaimOf(u commit.ChangeUnit) commit.TestClaim {
	evidence := ""
	switch u.TestStatus {
	case commit.TestPassed:
		evidence = "suite executed and passed"
	case commit.TestFailed:
		evidence = "suite executed and failed"
	case commit.TestSkipped:
		evidence = "suite intentionally skipped"
	case commit.TestUnknown:
		evidence = "suite not executed; result unknown"
	}
	return commit.TestClaim{TestName: u.TestName, Status: u.TestStatus, Evidence: evidence}
}

func (s *Source) renderBody(units []commit.ChangeUnit, claims []commit.TestClaim) string {
	var b strings.Builder
	b.WriteString("Changes:\n")
	for _, u := range units {
		fmt.Fprintf(&b, "- %s\n", u.Summary)
	}
	b.WriteString("\nTests:\n")
	if len(claims) == 0 {
		b.WriteString("- no test evidence recorded\n")
	}
	for _, c := range claims {
		fmt.Fprintf(&b, "- %s: %s (%s)\n", c.TestName, c.Status, c.Evidence)
	}
	return strings.TrimRight(b.String(), "\n")
}

func firstSource(set map[string]bool) string {
	for k := range set {
		return k
	}
	return "mocksummary://local"
}
