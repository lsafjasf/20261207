package service

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"memoryd/internal/mock"
	"memoryd/internal/model"
	"memoryd/internal/store"
)

func testService(t *testing.T) (*Service, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	return NewWithClock(st, mock.New(), func() time.Time { return now }), dir
}

func createMemory(t *testing.T, svc *Service, id, kind, content string, version int) {
	t.Helper()
	_, _, err := svc.CreateMemory(model.CreateMemoryRequest{
		Operator: "seed",
		Memory: model.MemoryInput{
			ID: id, Kind: kind, Content: content, Version: version,
		},
	})
	if err != nil {
		t.Fatalf("create %s: %v", id, err)
	}
}

func TestTombstoneBlocksOldSessionAndImport(t *testing.T) {
	svc, _ := testService(t)
	createMemory(t, svc, "mem-old", "preference", "user prefers dark mode", 2)
	deleted, err := svc.DeleteMemory("mem-old", model.DeleteRequest{
		Operator: "user", Reason: "privacy",
	})
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if len(deleted.Tombstones) != 1 || deleted.Tombstones[0].MemoryID != "mem-old" {
		t.Fatalf("expected tombstone for mem-old, got %+v", deleted.Tombstones)
	}
	old := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	sessionResult, err := svc.Ingest(model.IngestRequest{
		Operator: "replayer", Source: "session", SessionID: "sess-1",
		OriginVersion: 2, CapturedAt: old,
		Memories: []model.MemoryInput{{
			ID: "mem-old", Kind: "preference", Content: "user prefers dark mode",
			Version: 2, OriginKey: "origin-dark", CapturedAt: &old,
		}},
	})
	if err != nil {
		t.Fatalf("session replay: %v", err)
	}
	if sessionResult.Receipt.Status != model.ReceiptBlocked {
		t.Fatalf("session receipt status = %s", sessionResult.Receipt.Status)
	}
	if sessionResult.Receipt.BlockedAt == nil ||
		sessionResult.Receipt.BlockedAt.Path != "memories[0]" ||
		sessionResult.Receipt.BlockedAt.Reason != "tombstone_memory_id" {
		t.Fatalf("session blocked at = %+v", sessionResult.Receipt.BlockedAt)
	}

	importResult, err := svc.Ingest(model.IngestRequest{
		Operator: "importer", Source: "import", PackageID: "pkg-1",
		OriginVersion: 1, CapturedAt: old,
		Memories: []model.MemoryInput{{
			ID: "mem-new-id", Kind: "preference", Content: "user prefers dark mode",
			Version: 1, OriginKey: originKey("preference", "user prefers dark mode"), CapturedAt: &old,
		}},
	})
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if importResult.Receipt.Status != model.ReceiptBlocked {
		t.Fatalf("import receipt status = %s", importResult.Receipt.Status)
	}
	if got := importResult.Receipt.BlockedAt.Reason; got != "tombstone_origin_key" {
		t.Fatalf("import block reason = %s", got)
	}
	if importResult.Receipt.Version <= deleted.Receipt.Version {
		t.Fatalf("receipt versions must advance: delete=%d import=%d",
			deleted.Receipt.Version, importResult.Receipt.Version)
	}
	memory, err := svc.GetMemory("mem-old")
	if err != nil {
		t.Fatalf("get deleted memory: %v", err)
	}
	if memory.Status != model.MemoryDeleted {
		t.Fatalf("tombstoned memory status = %s", memory.Status)
	}
}

func TestIngestSkipsStaleAndBlocksSameVersionConflict(t *testing.T) {
	svc, _ := testService(t)
	createMemory(t, svc, "mem-versioned", "fact", "current value", 3)
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)

	stale, err := svc.Ingest(model.IngestRequest{
		Operator: "importer", Source: "import", PackageID: "pkg-stale",
		OriginVersion: 2, CapturedAt: now,
		Memories: []model.MemoryInput{{
			ID: "mem-versioned", Kind: "fact", Content: "older value",
			Version: 2, CapturedAt: &now,
		}},
	})
	if err != nil {
		t.Fatalf("stale ingest: %v", err)
	}
	if len(stale.SkippedStale) != 1 || stale.SkippedStale[0] != "mem-versioned" {
		t.Fatalf("stale result = %+v", stale)
	}
	memory, err := svc.GetMemory("mem-versioned")
	if err != nil {
		t.Fatalf("get memory: %v", err)
	}
	if memory.Version != 3 || memory.Content != "current value" {
		t.Fatalf("stale import overwrote memory: %+v", memory)
	}

	conflict, err := svc.Ingest(model.IngestRequest{
		Operator: "importer", Source: "import", PackageID: "pkg-conflict",
		OriginVersion: 3, CapturedAt: now,
		Memories: []model.MemoryInput{{
			ID: "mem-versioned", Kind: "fact", Content: "different value",
			Version: 3, CapturedAt: &now,
		}},
	})
	if err != nil {
		t.Fatalf("conflict ingest: %v", err)
	}
	if conflict.Receipt.Status != model.ReceiptBlocked ||
		conflict.Receipt.BlockedAt == nil ||
		conflict.Receipt.BlockedAt.Reason != "version_conflict" {
		t.Fatalf("conflict receipt = %+v", conflict.Receipt)
	}
	memory, _ = svc.GetMemory("mem-versioned")
	if memory.Content != "current value" {
		t.Fatalf("version conflict overwrote memory: %+v", memory)
	}
}

func TestPurgeFailureRetryDeliversVersionedJSON(t *testing.T) {
	svc, _ := testService(t)
	createMemory(t, svc, "mem-locked", "preference", "keep this until task confirms", 1)
	if err := svc.SeedReference(model.DerivedReference{
		ID: "ref-locked", SourceMemoryID: "mem-locked",
		Kind: "cache", Path: "cache/mem-locked", Version: 1,
		LockedByTask: "task-1",
	}); err != nil {
		t.Fatalf("seed ref: %v", err)
	}
	if err := svc.SeedTask(model.Task{ID: "task-1", Status: model.TaskRunning}); err != nil {
		t.Fatalf("seed task: %v", err)
	}

	deleted, err := svc.DeleteMemory("mem-locked", model.DeleteRequest{Operator: "user"})
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if deleted.Purge.Status != model.PurgeFailed {
		t.Fatalf("purge status = %s", deleted.Purge.Status)
	}
	if deleted.Receipt.BlockedAt == nil || deleted.Receipt.BlockedAt.TaskID != "task-1" {
		t.Fatalf("delete blocked_at = %+v", deleted.Receipt.BlockedAt)
	}
	first := deleted.Purge.LatestDelivery
	if first == nil {
		t.Fatal("missing first purge delivery")
	}
	assertDelivery(t, first.Path, "user", []string{"mem-locked"}, true)

	if _, _, err := svc.ConfirmTask("task-1", model.ConfirmTaskRequest{Operator: "operator"}); err != nil {
		t.Fatalf("confirm task: %v", err)
	}
	retried, err := svc.RetryPurge(deleted.Purge.ID, model.RetryRequest{Operator: "operator"})
	if err != nil {
		t.Fatalf("retry purge: %v", err)
	}
	if retried.Purge.Status != model.PurgeComplete {
		t.Fatalf("retry status = %s", retried.Purge.Status)
	}
	second := retried.Purge.LatestDelivery
	if second == nil || second.Version <= first.Version {
		t.Fatalf("retry delivery did not advance version: first=%+v second=%+v", first, second)
	}
	assertDelivery(t, second.Path, "operator", []string{"mem-locked"}, false)
}

func TestRestoreTombstonePrecedenceAllowScopeAndReconfirmation(t *testing.T) {
	svc, dir := testService(t)
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	captured := now.Add(-72 * time.Hour)
	expiredAt := now.Add(-24 * time.Hour)
	createMemory(t, svc, "mem-dead", "preference", "old dark preference", 2)
	createMemory(t, svc, "mem-keep", "preference", "keep concise examples", 2)
	backup := model.Backup{
		ID: "backup-old", Version: 3, CapturedAt: captured,
		Memories: []model.Memory{
			{ID: "mem-dead", Kind: "preference", Content: "old dark preference",
				Version: 2, Status: model.MemoryActive, OriginKey: "origin-dead", CapturedAt: &captured},
			{ID: "mem-keep", Kind: "preference", Content: "keep concise examples",
				Version: 3, Status: model.MemoryActive, OriginKey: "origin-keep", CapturedAt: &captured},
			{ID: "mem-expired", Kind: "summary", Content: "",
				Version: 4, Status: model.MemoryActive, Expired: true, ExpiredAt: &expiredAt,
				CapturedAt: &captured},
		},
		References: []model.DerivedReference{{
			ID: "ref-old", SourceMemoryID: "mem-dead", Kind: "summary",
			Path: "summary/mem-dead", Version: 2, Status: model.RefActive,
		}},
		Tasks: []model.Task{
			{ID: "task-run", Status: model.TaskRunning, Caller: "runner", UpdatedAt: captured},
			{ID: "task-done", Status: model.TaskCompleted, Caller: "indexer", UpdatedAt: captured},
		},
	}
	if err := svc.PutBackup(backup); err != nil {
		t.Fatalf("put backup: %v", err)
	}
	if err := svc.SeedTask(model.Task{ID: "task-run", Status: model.TaskRunning}); err != nil {
		t.Fatalf("seed task: %v", err)
	}
	if _, err := svc.DeleteMemory("mem-dead", model.DeleteRequest{Operator: "user"}); err != nil {
		t.Fatalf("delete: %v", err)
	}

	req := model.RestoreRequest{
		BackupID: backup.ID, Operator: "restore-op",
		Allow: model.RestoreAllow{Kinds: []string{"preference", "summary"}, IncludeDerived: true},
	}
	plan, previewReceipt, err := svc.PreviewRestore(req)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if !contains(plan.Diff.BlockedByTombstone, "mem-dead") {
		t.Fatalf("tombstoned memory missing from plan diff: %+v", plan.Diff)
	}
	if !contains(plan.Diff.ExpiredSummaries, "mem-expired") {
		t.Fatalf("expired summary not planned: %+v", plan.Diff)
	}
	if !contains(plan.Diff.TasksNeedingReconfirmation, "task-run") {
		t.Fatalf("running task not flagged: %+v", plan.Diff)
	}
	if plan.BlockedAt == nil || previewReceipt.BlockedAt == nil {
		t.Fatal("plan and preview receipt must expose the blocking location")
	}

	restored, err := svc.ExecuteRestore(req)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if restored.Record.Status != model.ReceiptPartial {
		t.Fatalf("restore status = %s", restored.Record.Status)
	}
	if restored.Receipt.BlockedAt == nil ||
		!contains(restored.Record.ReconfirmationRequired, "task-run") {
		t.Fatalf("restore did not preserve block/reconfirmation: %+v", restored.Record)
	}
	dead, err := svc.GetMemory("mem-dead")
	if err != nil {
		t.Fatalf("get dead: %v", err)
	}
	if dead.Status != model.MemoryDeleted || dead.Content != "old dark preference" {
		t.Fatalf("tombstoned memory was overwritten: %+v", dead)
	}
	expired, err := svc.GetMemory("mem-expired")
	if err != nil {
		t.Fatalf("get expired summary: %v", err)
	}
	if expired.ContentSource != "local-mock" || expired.Content == "" {
		t.Fatalf("expired summary not taken from mock: %+v", expired)
	}
	task, err := svc.GetTask("task-run")
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if task.Status != model.TaskAwaiting {
		t.Fatalf("running task status = %s", task.Status)
	}
	tomb, err := svc.GetTombstone("mem-dead")
	if err != nil {
		t.Fatalf("get tombstone: %v", err)
	}
	if !contains(tomb.SupersededBackups, backup.ID) {
		t.Fatalf("tombstone did not record superseded backup: %+v", tomb.SupersededBackups)
	}

	if _, _, err := svc.ConfirmTask("task-run", model.ConfirmTaskRequest{Operator: "restore-op"}); err != nil {
		t.Fatalf("confirm task: %v", err)
	}
	secondReq := model.RestoreRequest{
		BackupID: backup.ID, Operator: "restore-op",
		Allow: model.RestoreAllow{
			MemoryIDs: []string{"mem-keep"}, Kinds: []string{"preference"},
			TaskIDs: []string{"task-run"},
		},
		ConfirmedTasks: []string{"task-run"},
	}
	second, err := svc.ExecuteRestore(secondReq)
	if err != nil {
		t.Fatalf("second restore: %v", err)
	}
	if !contains(second.Plan.Diff.BlockedByTombstone, "mem-dead") {
		t.Fatalf("tombstone did not take precedence over allow scope: %+v", second.Plan.Diff)
	}
	if !contains(second.Plan.Diff.ExcludedByScope, "mem-expired") {
		t.Fatalf("expected expired summary to be excluded by the narrow allow scope: %+v", second.Plan.Diff)
	}
	task, err = svc.GetTask("task-run")
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if task.Status != model.TaskRunning || task.ConfirmedBy != "restore-op" {
		t.Fatalf("reconfirmed task = %+v", task)
	}

	history := svc.ListHistory()
	if len(history) < 3 {
		t.Fatalf("history snapshot count = %d", len(history))
	}
	last := history[len(history)-1]
	if last.Diff == nil || !contains(last.Diff.BlockedByTombstone, "mem-dead") {
		t.Fatalf("restore diff not preserved in history: %+v", last)
	}
	if _, err := os.Stat(filepath.Join(dir, "history", last.ID+".json")); err != nil {
		t.Fatalf("history snapshot file missing: %v", err)
	}
}

func assertDelivery(t *testing.T, path, operator string, memoryIDs []string, wantFailure bool) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("delivery file %s: %v", path, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read delivery: %v", err)
	}
	var delivery model.PurgeDelivery
	if err := json.Unmarshal(data, &delivery); err != nil {
		t.Fatalf("decode delivery: %v", err)
	}
	if delivery.Operator != operator {
		t.Fatalf("delivery operator = %s, want %s", delivery.Operator, operator)
	}
	for _, id := range memoryIDs {
		if !contains(delivery.Scope.MemoryIDs, id) {
			t.Fatalf("delivery scope %+v missing %s", delivery.Scope, id)
		}
	}
	if wantFailure && len(delivery.Failures) == 0 {
		t.Fatal("expected failure details in first delivery")
	}
	if !wantFailure && len(delivery.Failures) != 0 {
		t.Fatalf("expected clean retry delivery, got %+v", delivery.Failures)
	}
}
