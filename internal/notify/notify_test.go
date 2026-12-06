package notify

import (
	"testing"
	"time"

	"sdkdep/internal/model"
	"sdkdep/internal/store"
)

func testService(t *testing.T) *Service {
	t.Helper()
	state := store.NewStateStore(t.TempDir(), t.TempDir())
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	state.Clock = func() time.Time { return now }
	return &Service{State: state}
}

func TestNotificationCreatesThenSuppressesRepeatReminders(t *testing.T) {
	service := testService(t)
	impacts := []model.ProjectImpact{
		{ProjectID: "svc-a", Owner: "o@example.com", Team: "core",
			UsagePoints: []model.UsagePoint{{Symbol: "io/ioutil"}}},
	}
	batch := model.Batch{ID: "b1", ProjectIDs: []string{"svc-a"}}

	first, err := service.PlanNotification(batch, impacts, "run-1")
	if err != nil {
		t.Fatalf("first plan: %v", err)
	}
	if len(first.Receipts) != 1 || first.Receipts[0].Status != "notified" {
		t.Fatalf("unexpected first plan: %+v", first)
	}
	if _, err := service.Commit(first); err != nil {
		t.Fatalf("commit: %v", err)
	}

	second, err := service.PlanNotification(batch, impacts, "run-2")
	if err != nil {
		t.Fatalf("second plan: %v", err)
	}
	if len(second.Receipts) != 1 || second.Receipts[0].RemindCount != 2 {
		t.Fatalf("repeat should increment remind count: %+v", second)
	}
	if _, err := service.Commit(second); err != nil {
		t.Fatalf("commit second: %v", err)
	}

	if _, err := service.MarkUpgraded("svc-a"); err != nil {
		t.Fatalf("mark upgraded: %v", err)
	}
	third, err := service.PlanNotification(batch, impacts, "run-3")
	if err != nil {
		t.Fatalf("third plan: %v", err)
	}
	if len(third.Receipts) != 0 || len(third.Skipped) != 1 {
		t.Fatalf("upgraded caller must be suppressed: %+v", third)
	}
}

func TestMigratedProjectIsSkipped(t *testing.T) {
	service := testService(t)
	impacts := []model.ProjectImpact{{ProjectID: "svc-done"}}
	batch := model.Batch{ID: "b2", ProjectIDs: []string{"svc-done"}}

	plan, err := service.PlanNotification(batch, impacts, "run-1")
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if len(plan.Receipts) != 0 || len(plan.Skipped) != 1 {
		t.Fatalf("migrated project should be skipped: %+v", plan)
	}
}

func TestExpireDueMovesExpiredApprovals(t *testing.T) {
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	approvals := []model.Approval{
		{ID: "a1", Status: "approved", ExpiresAt: now.Add(-time.Hour)},
		{ID: "a2", Status: "approved", ExpiresAt: now.Add(time.Hour)},
	}
	got := ExpireDue(approvals, now)
	if got[0].Status != "expired" || got[1].Status != "approved" {
		t.Fatalf("unexpected expiry result: %+v", got)
	}
}
