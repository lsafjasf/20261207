package mock_test

import (
	"testing"

	"handoff-gateway/internal/mock"
)

func TestRunIsolatedScenarioPasses(t *testing.T) {
	t.Parallel()
	report, err := mock.RunIsolated(t.TempDir(), true)
	if err != nil {
		t.Fatalf("RunIsolatedScenario: %v", err)
	}
	if report == nil {
		t.Fatal("nil report")
	}
	if !report.OK {
		for _, c := range report.Cases {
			if !c.Passed {
				t.Errorf("case failed: %s expected=%s actual=%s code=%s detail=%s",
					c.Name, c.Expected, c.Actual, c.Code, c.Detail)
			}
		}
		t.Fatalf("mock report not OK: reconcile=%+v", report.Reconcile)
	}
	if len(report.Cases) < 10 {
		t.Fatalf("mock cases = %d, want at least 10", len(report.Cases))
	}
	if !report.FailureNoExpansion || !report.OldAgentReclaimed || !report.ExpiredLeaseBlocked {
		t.Fatalf("security invariants not all true: %+v", report)
	}
	if report.Reconcile == nil || !report.Reconcile.OK {
		t.Fatalf("reconcile report invalid: %+v", report.Reconcile)
	}
}
