package persistence

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"taskmemory/internal/memory"
)

func sampleSnapshot() *memory.Snapshot {
	store := memory.New(memory.DefaultPolicy(), nil)
	store.Submit(memory.Message{MsgID: "m1", TaskID: "t1", Run: 1, Kind: memory.KindFact, Source: "src-1", Content: "hello"})
	return store.Snapshot()
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "checkpoint.json")
	st := NewStore(path, time.Now)

	if got, err := st.Load(); err != nil || got != nil {
		t.Fatalf("missing file should yield nil snapshot, got=%v err=%v", got, err)
	}
	if err := st.Save(sampleSnapshot()); err != nil {
		t.Fatalf("save: %v", err)
	}
	snap, err := st.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	task, ok := snap.Tasks["t1"]
	if !ok || len(task.Entries) != 1 || task.Entries[0].Content != "hello" {
		t.Fatalf("recovered task wrong: %+v", task)
	}
}

func TestTamperedChecksumRejected(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "checkpoint.json")
	st := NewStore(path, time.Now)
	if err := st.Save(sampleSnapshot()); err != nil {
		t.Fatalf("save: %v", err)
	}

	raw, _ := os.ReadFile(path)
	var env map[string]any
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	env["checksum"] = "deadbeef"
	tampered, _ := json.MarshalIndent(env, "", "  ")
	if err := os.WriteFile(path, tampered, 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := st.Load()
	if !errors.Is(err, ErrChecksum) {
		t.Fatalf("tampered load err = %v, want ErrChecksum", err)
	}
}

func TestPayloadTamperingRejected(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "checkpoint.json")
	st := NewStore(path, time.Now)
	if err := st.Save(sampleSnapshot()); err != nil {
		t.Fatalf("save: %v", err)
	}

	raw, _ := os.ReadFile(path)
	var env Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	env.Payload.Tasks["t1"].Entries[0].Content = "forged"
	forged, _ := json.MarshalIndent(env, "", "  ")
	if err := os.WriteFile(path, forged, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Load(); !errors.Is(err, ErrChecksum) {
		t.Fatalf("payload tampering err = %v, want ErrChecksum", err)
	}
}

func TestUnsupportedVersionRejected(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "checkpoint.json")
	st := NewStore(path, time.Now)
	if err := st.Save(sampleSnapshot()); err != nil {
		t.Fatalf("save: %v", err)
	}
	raw, _ := os.ReadFile(path)
	var env map[string]any
	_ = json.Unmarshal(raw, &env)
	env["schema_version"] = 999
	body, _ := json.MarshalIndent(env, "", "  ")
	_ = os.WriteFile(path, body, 0o644)

	if _, err := st.Load(); !errors.Is(err, ErrVersion) {
		t.Fatalf("version err = %v, want ErrVersion", err)
	}
}

func TestRecoveryAndArchiveDelivery(t *testing.T) {
	dir := t.TempDir()
	recoveryPath := filepath.Join(dir, "recovery.json")
	archivePath := filepath.Join(dir, "archive.json")
	at := time.Now()

	snap := sampleSnapshot()
	if err := DeliverRecovery(recoveryPath, snap, filepath.Join(dir, "checkpoint.json"), at); err != nil {
		t.Fatalf("deliver recovery: %v", err)
	}
	reportRaw, err := os.ReadFile(recoveryPath)
	if err != nil {
		t.Fatal(err)
	}
	var report RecoveryReport
	if err := json.Unmarshal(reportRaw, &report); err != nil {
		t.Fatal(err)
	}
	if !report.Validated || report.TaskCount != 1 {
		t.Fatalf("recovery report wrong: %+v", report)
	}

	task := snap.Tasks["t1"]
	if err := DeliverArchive(archivePath, []*memory.TaskState{task}, at); err != nil {
		t.Fatalf("deliver archive: %v", err)
	}
	// Second sweep appends rather than overwrites.
	if err := DeliverArchive(archivePath, []*memory.TaskState{task}, at); err != nil {
		t.Fatalf("append archive: %v", err)
	}
	archRaw, _ := os.ReadFile(archivePath)
	var delivered []DeliveredTask
	if err := json.Unmarshal(archRaw, &delivered); err != nil {
		t.Fatal(err)
	}
	if len(delivered) != 2 {
		t.Fatalf("archived entries = %d, want 2", len(delivered))
	}
}
