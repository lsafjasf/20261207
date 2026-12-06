package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"memoryd/internal/mock"
	"memoryd/internal/model"
	"memoryd/internal/service"
	"memoryd/internal/store"
)

type demoReport struct {
	DataDir                   string                `json:"data_dir"`
	DeletedMemory             string                `json:"deleted_memory"`
	TombstoneIDs              []string              `json:"tombstone_ids"`
	InitialPurgeStatus        string                `json:"initial_purge_status"`
	InitialPurgeDelivery      string                `json:"initial_purge_delivery"`
	RetryPurgeStatus          string                `json:"retry_purge_status"`
	RetryPurgeDelivery        string                `json:"retry_purge_delivery"`
	BlockedSessionReceipt     *model.Receipt        `json:"blocked_session_receipt"`
	BlockedImportReceipt      *model.Receipt        `json:"blocked_import_receipt"`
	RestorePlanID             string                `json:"restore_plan_id"`
	RestoreStatus             string                `json:"restore_status"`
	RestoreDiff               model.DifferenceScope `json:"restore_diff"`
	ExpiredSummarySource      string                `json:"expired_summary_source"`
	ReconfirmationRequired    []string              `json:"reconfirmation_required"`
	TaskStatusAfterConfirm    string                `json:"task_status_after_confirm"`
	DeletedMemoryStillDeleted bool                  `json:"deleted_memory_still_deleted"`
	HistorySnapshotCount      int                   `json:"history_snapshot_count"`
	LatestHistorySnapshot     string                `json:"latest_history_snapshot"`
}

func runDemo() error {
	dir, err := os.MkdirTemp("", "memoryd-demo-*")
	if err != nil {
		return err
	}
	st, err := store.Open(dir)
	if err != nil {
		return err
	}
	svc := service.New(st, mock.New())
	now := time.Now().UTC()
	capturedAt := now.Add(-72 * time.Hour)

	if _, _, err := svc.CreateMemory(model.CreateMemoryRequest{
		Operator: "seed",
		Memory: model.MemoryInput{
			ID: "mem-pref-dark", Kind: "preference",
			Content: "user prefers dark mode in every workspace", Version: 2,
			SessionID: "sess-old", OriginKey: "origin-pref-dark",
		},
	}); err != nil {
		return err
	}
	if _, _, err := svc.CreateMemory(model.CreateMemoryRequest{
		Operator: "seed",
		Memory: model.MemoryInput{
			ID: "mem-sum-dark", Kind: "summary",
			Content: "summary of the dark-mode preference", Version: 2,
			SessionID: "sess-old", DerivedFrom: []string{"mem-pref-dark"},
			OriginKey: "origin-sum-dark",
		},
	}); err != nil {
		return err
	}
	if _, _, err := svc.CreateMemory(model.CreateMemoryRequest{
		Operator: "seed",
		Memory: model.MemoryInput{
			ID: "mem-pref-lang", Kind: "preference",
			Content: "user prefers concise Go examples", Version: 4,
			OriginKey: "origin-pref-lang",
		},
	}); err != nil {
		return err
	}
	if err := svc.SeedTask(model.Task{ID: "task-review", Status: model.TaskRunning, Caller: "review-agent"}); err != nil {
		return err
	}
	if err := svc.SeedTask(model.Task{ID: "task-index", Status: model.TaskCompleted, Caller: "indexer"}); err != nil {
		return err
	}
	backup := mock.BackupSeed(capturedAt)
	for _, ref := range backup.References {
		if err := svc.SeedReference(ref); err != nil {
			return err
		}
	}
	if err := svc.PutBackup(backup); err != nil {
		return err
	}

	deleted, err := svc.DeleteMemory("mem-pref-dark", model.DeleteRequest{
		Operator: "user", Reason: "privacy deletion", IncludeDerived: true,
	})
	if err != nil {
		return err
	}
	if deleted.Purge.Status != model.PurgeFailed {
		return fmt.Errorf("expected locked derived reference to make the first purge retryable, got %s", deleted.Purge.Status)
	}
	initialPurgeStatus := deleted.Purge.Status
	initialDelivery := ""
	if deleted.Purge.LatestDelivery != nil {
		initialDelivery = deleted.Purge.LatestDelivery.Path
	}
	if deleted.Receipt.BlockedAt == nil || deleted.Receipt.BlockedAt.TaskID != "task-review" {
		return fmt.Errorf("expected versioned delete receipt to point at task-review lock")
	}

	session, err := svc.Ingest(mock.OldSessionReplay(capturedAt))
	if err != nil {
		return err
	}
	if session.Receipt.Status != model.ReceiptBlocked {
		return fmt.Errorf("old session replay was not blocked: %s", session.Receipt.Status)
	}
	if session.Receipt.BlockedAt == nil || session.Receipt.BlockedAt.Path == "" {
		return fmt.Errorf("blocked session receipt has no blocking path")
	}

	imported, err := svc.Ingest(mock.LegacyImport(capturedAt))
	if err != nil {
		return err
	}
	if imported.Receipt.Status != model.ReceiptBlocked {
		return fmt.Errorf("legacy import was not blocked: %s", imported.Receipt.Status)
	}

	req := model.RestoreRequest{
		BackupID: backup.ID, Operator: "restore-operator",
		Allow: model.RestoreAllow{Kinds: []string{"preference", "summary"}, IncludeDerived: true},
	}
	plan, _, err := svc.PreviewRestore(req)
	if err != nil {
		return err
	}
	if len(plan.Diff.BlockedByTombstone) == 0 || plan.BlockedAt == nil {
		return fmt.Errorf("restore plan did not give tombstones precedence")
	}
	if len(plan.Diff.TasksNeedingReconfirmation) != 1 {
		return fmt.Errorf("expected one running task needing reconfirmation, got %v", plan.Diff.TasksNeedingReconfirmation)
	}

	restored, err := svc.ExecuteRestore(req)
	if err != nil {
		return err
	}
	if restored.Record.Status != model.ReceiptPartial {
		return fmt.Errorf("expected partial restore, got %s", restored.Record.Status)
	}
	if restored.Receipt.BlockedAt == nil {
		return fmt.Errorf("restore receipt has no blocked location")
	}
	latest, err := svc.GetMemory("mem-sum-expired")
	if err != nil {
		return err
	}
	if latest.ContentSource != "local-mock" || latest.Content == "" {
		return fmt.Errorf("expired summary was not recovered from local mock")
	}
	task, err := svc.GetTask("task-review")
	if err != nil {
		return err
	}
	if task.Status != model.TaskAwaiting {
		return fmt.Errorf("running backup task was not paused for reconfirmation: %s", task.Status)
	}

	if _, _, err := svc.ConfirmTask("task-review", model.ConfirmTaskRequest{
		Operator: "restore-operator", Reason: "operator reconfirmed the running task",
	}); err != nil {
		return err
	}
	retried, err := svc.RetryPurge(deleted.Purge.ID, model.RetryRequest{Operator: "user"})
	if err != nil {
		return err
	}
	if retried.Purge.Status != model.PurgeComplete {
		return fmt.Errorf("purge retry did not complete: %s", retried.Purge.Status)
	}
	if retried.Receipt.DeliveryPath == "" {
		return fmt.Errorf("retry did not deliver a versioned JSON file")
	}
	if _, err := os.Stat(retried.Receipt.DeliveryPath); err != nil {
		return fmt.Errorf("delivery file missing: %w", err)
	}

	stillDeleted, err := svc.GetMemory("mem-pref-dark")
	if err != nil {
		return err
	}
	if stillDeleted.Status != model.MemoryDeleted {
		return fmt.Errorf("tombstoned memory was resurrected")
	}
	history := svc.ListHistory()
	if len(history) < 2 {
		return fmt.Errorf("expected delete and restore history snapshots, got %d", len(history))
	}

	task, _ = svc.GetTask("task-review")
	report := demoReport{
		DataDir: dir, DeletedMemory: "mem-pref-dark",
		TombstoneIDs:          append([]string(nil), deleted.Receipt.TombstoneIDs...),
		InitialPurgeStatus:    initialPurgeStatus,
		InitialPurgeDelivery:  initialDelivery,
		RetryPurgeStatus:      retried.Purge.Status,
		BlockedSessionReceipt: session.Receipt,
		BlockedImportReceipt:  imported.Receipt,
		RestorePlanID:         plan.ID, RestoreStatus: restored.Record.Status,
		RestoreDiff:               restored.Record.Diff,
		ExpiredSummarySource:      latest.ContentSource,
		ReconfirmationRequired:    append([]string(nil), restored.Record.ReconfirmationRequired...),
		TaskStatusAfterConfirm:    task.Status,
		DeletedMemoryStillDeleted: stillDeleted.Status == model.MemoryDeleted,
		HistorySnapshotCount:      len(history),
		LatestHistorySnapshot:     history[len(history)-1].ID,
	}
	if retried.Purge.LatestDelivery != nil {
		report.RetryPurgeDelivery = retried.Purge.LatestDelivery.Path
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		return err
	}
	return nil
}
