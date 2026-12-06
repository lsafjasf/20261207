package store_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"handoff-gateway/internal/domain"
	"handoff-gateway/internal/store"
)

func TestOpenUpdateAndReloadJSONCollections(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	clock := domain.NewFakeClock(time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC))
	repository, err := store.Open(dir, clock)
	if err != nil {
		t.Fatalf("Open first store: %v", err)
	}
	if err := repository.Update(func(data *domain.Data) error {
		data.Meta.SchemaVersion = domain.SchemaVersion
		data.Meta.RunSequence = 1
		data.Agents = append(data.Agents, domain.Agent{
			ID: "agent-test", Name: "Test Agent", Role: domain.RoleAgent, Status: "active",
			CreatedAt: clock.Now(),
		})
		data.Leases = append(data.Leases, domain.Lease{
			ID: "lease-test", RunNumber: 1, TaskID: "task-test", AgentID: "agent-test",
			Status: domain.LeaseActive, IssuedAt: clock.Now(), ExpiresAt: clock.Now().Add(time.Hour),
		})
		return nil
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}

	expectedFiles := []string{
		"meta.json", "agents.json", "memories.json", "runs.json", "handoffs.json",
		"authorizations.json", "leases.json", "snapshots.json", "audit-events.json",
	}
	for _, name := range expectedFiles {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err != nil || info.Size() == 0 {
			t.Fatalf("expected non-empty %s, stat err=%v", name, err)
		}
	}

	reloaded, err := store.Open(dir, clock)
	if err != nil {
		t.Fatalf("Open reload: %v", err)
	}
	var agents []domain.Agent
	var leases []domain.Lease
	if err := reloaded.View(func(data *domain.Data) error {
		agents = append(agents, data.Agents...)
		leases = append(leases, data.Leases...)
		return nil
	}); err != nil {
		t.Fatalf("View reload: %v", err)
	}
	if len(agents) != 1 || agents[0].ID != "agent-test" {
		t.Fatalf("agents not reloaded: %#v", agents)
	}
	if len(leases) != 1 || leases[0].ID != "lease-test" || leases[0].ExpiresAt.Equal(clock.Now().Add(time.Hour)) == false {
		t.Fatalf("leases not reloaded correctly: %#v", leases)
	}
}

func TestWriteJSONAtomic(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "value.json")
	if err := store.WriteJSONAtomic(path, map[string]string{"ok": "true"}); err != nil {
		t.Fatalf("WriteJSONAtomic: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read written file: %v", err)
	}
	if string(raw) == "" || raw[len(raw)-1] != '\n' {
		t.Fatalf("unexpected JSON payload suffix: %q", raw)
	}
}
