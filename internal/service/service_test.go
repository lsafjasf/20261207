package service

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"mutriage/domain"
	"mutriage/internal/mockassert"
	"mutriage/internal/triage"
)

func newTestService(t *testing.T) (*Service, domain.Run) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "data")
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	mock := mockassert.New(
		mockassert.Scenario{MutantID: "m-survive", TestVersion: "tv1", Results: []domain.TestResult{
			{TestID: "t1", Status: domain.StatusPass},
			{TestID: "t2", Status: domain.StatusPass},
		}},
		mockassert.Scenario{MutantID: "m-timeout", TestVersion: "tv1", Results: []domain.TestResult{
			{TestID: "t1", Status: domain.StatusPass},
			{TestID: "t2", Status: domain.StatusTimeout},
		}},
		mockassert.Scenario{MutantID: "m-kill", TestVersion: "tv1", Results: []domain.TestResult{
			{TestID: "t1", Status: domain.StatusFail, Message: "assertion gap"},
		}},
	)
	svc := New(dir, mock).WithClock(clock)

	fv := domain.FileVersion{Path: "x.go", Version: "v1", SHA256: "h1"}
	if err := svc.RegisterChange(domain.Change{
		ID: "c1", File: fv, ChangedAt: now,
		Lines: []domain.LineRange{{Start: 1, End: 5}}, Summary: "test change",
	}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"m-survive", "m-timeout", "m-kill"} {
		if err := svc.AddMutant(domain.Mutant{
			ID: id, ChangeID: "c1", File: fv, Line: 2, Kind: "k",
			Original: "a", Mutated: "b",
		}); err != nil {
			t.Fatal(err)
		}
	}
	run, err := svc.StartRun("tv1", "first")
	if err != nil {
		t.Fatal(err)
	}
	return svc, run
}

func TestRunAllSeparatesTimeoutFromPass(t *testing.T) {
	svc, run := newTestService(t)
	executed, skipped, err := svc.RunAll(run.Number)
	if err != nil {
		t.Fatal(err)
	}
	if len(executed) != 3 || len(skipped) != 0 {
		t.Fatalf("executed=%d skipped=%d, want 3/0", len(executed), len(skipped))
	}

	verdicts := map[string]domain.MutantStatus{}
	for _, r := range executed {
		verdicts[r.MutantID] = r.Verdict
	}
	if verdicts["m-survive"] != domain.MutantSurvived {
		t.Errorf("m-survive = %s, want survived", verdicts["m-survive"])
	}
	if verdicts["m-timeout"] != domain.MutantTimeoutOnly {
		t.Errorf("m-timeout = %s, want timeout_only", verdicts["m-timeout"])
	}
	if verdicts["m-kill"] != domain.MutantKilled {
		t.Errorf("m-kill = %s, want killed", verdicts["m-kill"])
	}

	// 被杀死的变异不允许进入分诊。
	if _, err := svc.OpenTriage("m-kill"); !errors.Is(err, triage.ErrKilledMutant) {
		t.Fatalf("open killed err = %v, want ErrKilledMutant", err)
	}
}
