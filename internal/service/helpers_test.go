package service_test

import (
	"testing"
	"time"

	"handoff-gateway/internal/domain"
	"handoff-gateway/internal/service"
	"handoff-gateway/internal/store"
)

func newSeededService(t *testing.T) (*service.Service, *domain.FakeClock) {
	t.Helper()
	dir := t.TempDir()
	clock := domain.NewFakeClock(time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC))
	repository, err := store.Open(dir, clock)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	svc := service.New(repository)
	if err := svc.SeedMockData(); err != nil {
		t.Fatalf("seed mock data: %v", err)
	}
	return svc, clock
}

func managerActor() domain.Actor {
	return domain.Actor{ID: service.SeedManager, Role: domain.RoleManager}
}

func primaryRequest(ttl time.Duration) service.HandoffRequest {
	return service.HandoffRequest{
		Actor:         managerActor(),
		TaskID:        service.SeedTaskPrimary,
		SourceAgentID: service.SeedAgentOld,
		TargetAgentID: service.SeedAgentNew,
		LeaseTTL:      ttl,
	}
}

func createAndConfirmPrimary(t *testing.T, svc *service.Service, ttl time.Duration) *domain.Handoff {
	t.Helper()
	handoff, err := svc.CreateHandoff(primaryRequest(ttl))
	if err != nil {
		t.Fatalf("create handoff: %v", err)
	}
	for _, item := range handoff.Checklist {
		handoff, err = svc.ConfirmItem(handoff.ID, item.ID, service.ItemAction{
			Actor: managerActor(), Note: "test confirmation",
		})
		if err != nil {
			t.Fatalf("confirm item %s: %v", item.ID, err)
		}
	}
	if handoff.Status != domain.HandoffReady {
		t.Fatalf("handoff status after confirmations = %q, want %q", handoff.Status, domain.HandoffReady)
	}
	handoff, err = svc.ActivateHandoff(handoff.ID, managerActor())
	if err != nil {
		t.Fatalf("activate handoff: %v", err)
	}
	return handoff
}

func targetRecall(h *domain.Handoff, item domain.ChecklistItem) service.RecallRequest {
	return service.RecallRequest{
		Actor:     domain.Actor{ID: service.SeedAgentNew, Role: domain.RoleAgent},
		MemoryID:  item.MemoryID,
		GrantID:   item.GrantID,
		LeaseID:   h.LeaseID,
		HandoffID: h.ID,
		RunNumber: h.RunNumber,
	}
}
