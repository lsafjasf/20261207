package gate

import (
	"testing"
	"time"

	"sdkdep/internal/model"
)

func TestEvaluateBlocksUnmigratedProjects(t *testing.T) {
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	impacts := []model.ProjectImpact{
		{ProjectID: "done", UsagePoints: nil},
		{ProjectID: "open", UsagePoints: []model.UsagePoint{{Symbol: "io/ioutil"}}},
	}

	report := Evaluate(impacts, nil, func() time.Time { return now })
	if report.CanDecommission {
		t.Fatalf("decommission must be blocked")
	}
	if len(report.BlockingProjects) != 1 || report.BlockingProjects[0] != "open" {
		t.Fatalf("unexpected blockers: %v", report.BlockingProjects)
	}
	if len(report.MigratedProjects) != 1 || report.MigratedProjects[0] != "done" {
		t.Fatalf("unexpected migrated: %v", report.MigratedProjects)
	}
}

func TestEvaluateSeparatesActiveExceptions(t *testing.T) {
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	impacts := []model.ProjectImpact{
		{ProjectID: "excepted", UsagePoints: []model.UsagePoint{{Symbol: "x"}}},
	}
	approvals := []model.Approval{
		{
			ID: "ap-1", ProjectID: "excepted", Status: "approved",
			ExpiresAt: now.Add(24 * time.Hour),
		},
	}

	report := Evaluate(impacts, approvals, func() time.Time { return now })
	if report.CanDecommission {
		t.Fatalf("active exception still blocks decommission")
	}
	if len(report.ExceptionProjects) != 1 || len(report.BlockingProjects) != 0 {
		t.Fatalf("exceptions must be separate from hard blockers: %+v", report)
	}
}

func TestEvaluateAllowsFullMigration(t *testing.T) {
	now := time.Now()
	impacts := []model.ProjectImpact{{ProjectID: "done"}}
	report := Evaluate(impacts, nil, func() time.Time { return now })
	if !report.CanDecommission {
		t.Fatalf("fully migrated fleet should allow decommission: %s", report.Reason)
	}
}
