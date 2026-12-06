package mock_test

import (
	"testing"

	"memorymerge/internal/mock"
)

func TestRunReplayAllChecksPassAndRepeatable(t *testing.T) {
	dir := t.TempDir()
	report, err := mock.RunReplay(dir)
	if err != nil {
		t.Fatalf("RunReplay: %v", err)
	}
	if !report.OK {
		for _, c := range report.Checks {
			if !c.OK {
				t.Errorf("check %s (%s) failed: %s", c.ID, c.Name, c.Detail)
			}
		}
		t.Fatalf("replay report not OK: %d/%d passed", report.Counts["checks_passed"], report.Counts["checks_total"])
	}
	want := map[string]int{
		"memories":           17,
		"failures":           3,
		"snapshots":          4,
		"operations":         6,
		"operations_applied": 5,
		"deleted_sessions":   1,
	}
	for key, wantValue := range want {
		if got := report.Counts[key]; got != wantValue {
			t.Errorf("count %s=%d want %d", key, got, wantValue)
		}
	}

	// A second run against the same directory resets ledgers and stays green.
	again, err := mock.RunReplay(dir)
	if err != nil {
		t.Fatalf("second RunReplay: %v", err)
	}
	if !again.OK {
		t.Fatalf("second replay not OK: %+v", again.Counts)
	}
}
