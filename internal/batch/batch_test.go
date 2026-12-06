package batch

import (
	"testing"
	"time"

	"sdkdep/internal/model"
)

func TestPlanGroupsByTierOwnerVersion(t *testing.T) {
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	impacts := []model.ProjectImpact{
		{
			ProjectID: "svc-a", Owner: "alice@example.com",
			Versions: []string{"std-1.24.0"}, TotalCalls: 2_000_000,
			RiskLevel: "critical", UsagePoints: []model.UsagePoint{{}},
		},
		{
			ProjectID: "svc-b", Owner: "alice@example.com",
			Versions: []string{"std-1.24.0"}, TotalCalls: 500,
			RiskLevel: "low", UsagePoints: []model.UsagePoint{{}},
		},
		{
			ProjectID: "svc-c", Owner: "bob@example.com",
			Versions: []string{"std-1.20.0"}, TotalCalls: 300_000,
			RiskLevel: "high", UsagePoints: []model.UsagePoint{{}},
		},
	}

	batches := Plan(impacts, "run-test", now)
	if len(batches) != 3 {
		t.Fatalf("expected 3 batches (tier+owner+version keys), got %d", len(batches))
	}
	if batches[0].Tier != "tier-1-critical-volume" || batches[0].ProjectIDs[0] != "svc-a" {
		t.Fatalf("critical volume should be planned first: %+v", batches[0])
	}

	results := Query(batches, impacts)
	if len(results) != 3 || len(results[0].Impacts) != 1 {
		t.Fatalf("query output must embed affected projects per batch, got %+v", results)
	}
}

func TestPlanSkipsMigratedProjects(t *testing.T) {
	impacts := []model.ProjectImpact{
		{ProjectID: "svc-clean", Owner: "o", TotalCalls: 10},
	}
	if batches := Plan(impacts, "run-test", time.Now()); len(batches) != 0 {
		t.Fatalf("migrated project must not be batched, got %+v", batches)
	}
}
