package persist_test

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"schemamatrix/internal/model"
	"schemamatrix/internal/persist"
)

func testSnapshot(t *testing.T, dir string) persist.SnapshotRecord {
	t.Helper()
	payload := persist.SnapshotPayload{
		GateDecision: "defer_forced_switch",
		GateReason:   "旧客户端样本不足",
		MatrixVersions: []persist.SnapshotVersion{
			{Version: "1.2.0", ContractVersion: "event.request.v1", RequestKind: "legacy_request", RiskLevel: "medium", Status: "insufficient_samples", SampleCount: 1},
		},
		Summary: model.Summary{ClientCount: 1, ObservationCount: 1, MappingCount: 15},
	}
	record, err := persist.NewSnapshot(
		"Schema 兼容矩阵迁移快照",
		"field-map-20261207-v1",
		"event.request.v2",
		payload,
		time.Date(2026, 12, 6, 21, 0, 0, 0, time.UTC),
	)
	if err != nil {
		t.Fatalf("new snapshot: %v", err)
	}
	return record
}

func testRollback(snapshotID string) persist.RollbackRecord {
	return persist.NewRollback(
		snapshotID,
		"event.request.v1",
		"event.request.v2",
		"field-map-20261207-v1",
		"legacy_translation",
		"回退到旧请求翻译路径",
		time.Date(2026, 12, 6, 21, 0, 0, 0, time.UTC),
	)
}

func TestSaveTwiceKeepsSingleSnapshotAndRollback(t *testing.T) {
	dir := t.TempDir()
	store := persist.New(dir)
	snapshot := testSnapshot(t, dir)
	first, err := store.SaveSnapshot(snapshot)
	if err != nil {
		t.Fatalf("save snapshot: %v", err)
	}
	second, err := store.SaveSnapshot(snapshot)
	if err != nil {
		t.Fatalf("save snapshot again: %v", err)
	}
	if first.ID != second.ID || first.DedupeKey != second.DedupeKey {
		t.Fatalf("same payload produced different snapshot identity")
	}
	rollback := testRollback(first.ID)
	if _, err := store.SaveRollback(rollback); err != nil {
		t.Fatalf("save rollback: %v", err)
	}
	if _, err := store.SaveRollback(rollback); err != nil {
		t.Fatalf("save rollback again: %v", err)
	}

	var snapshots persist.SnapshotFile
	readFile(t, store.SnapshotPath(), &snapshots)
	if len(snapshots.Records) != 1 {
		t.Fatalf("got %d snapshots, want 1", len(snapshots.Records))
	}
	var rollbacks persist.RollbackFile
	readFile(t, store.RollbackPath(), &rollbacks)
	if len(rollbacks.Records) != 1 {
		t.Fatalf("got %d rollback points, want 1", len(rollbacks.Records))
	}
}

func TestSaveCleansPreexistingDuplicates(t *testing.T) {
	dir := t.TempDir()
	store := persist.New(dir)
	snapshot := testSnapshot(t, dir)
	if err := persist.WriteJSON(store.SnapshotPath(), persist.SnapshotFile{
		FormatVersion: persist.FormatVersion,
		Records:       []persist.SnapshotRecord{snapshot, snapshot, snapshot},
	}); err != nil {
		t.Fatalf("seed duplicate snapshots: %v", err)
	}
	rollback := testRollback(snapshot.ID)
	if err := persist.WriteJSON(store.RollbackPath(), persist.RollbackFile{
		FormatVersion: persist.FormatVersion,
		Records:       []persist.RollbackRecord{rollback, rollback},
	}); err != nil {
		t.Fatalf("seed duplicate rollbacks: %v", err)
	}
	if _, err := store.SaveSnapshot(snapshot); err != nil {
		t.Fatalf("save snapshot: %v", err)
	}
	if _, err := store.SaveRollback(rollback); err != nil {
		t.Fatalf("save rollback: %v", err)
	}

	var snapshots persist.SnapshotFile
	readFile(t, store.SnapshotPath(), &snapshots)
	if len(snapshots.Records) != 1 {
		t.Fatalf("duplicate snapshots were not collapsed: %d", len(snapshots.Records))
	}
	var rollbacks persist.RollbackFile
	readFile(t, store.RollbackPath(), &rollbacks)
	if len(rollbacks.Records) != 1 {
		t.Fatalf("duplicate rollback points were not collapsed: %d", len(rollbacks.Records))
	}
}

func TestSnapshotIdentityIsStable(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()
	first := testSnapshot(t, dirA)
	second := testSnapshot(t, dirB)
	if first.ID != second.ID || first.DedupeKey != second.DedupeKey || first.Checksum != second.Checksum {
		t.Fatalf("snapshot identity must depend on payload, not output directory")
	}
	if first.CreatedAt.Location() != time.UTC {
		t.Fatalf("created_at must be stored in UTC")
	}
}

func readFile(t *testing.T, path string, dst any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(data, dst); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
}
