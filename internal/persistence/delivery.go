package persistence

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"taskmemory/internal/memory"
)

// RecoveryReport is written to a JSON file after a restart validates data.
type RecoveryReport struct {
	RecoveredAt   time.Time           `json:"recovered_at"`
	Checkpoint    string              `json:"checkpoint"`
	Validated     bool                `json:"validated"`
	SchemaVersion int                 `json:"schema_version"`
	TaskCount     int                 `json:"task_count"`
	Tombstones    int                 `json:"tombstones"`
	Tasks         []*memory.TaskState `json:"tasks"`
	Note          string              `json:"note,omitempty"`
}

// DeliveredTask is one archived task delivered to the output JSON file.
type DeliveredTask struct {
	DeliveredAt time.Time         `json:"delivered_at"`
	Reason      string            `json:"reason"`
	Task        *memory.TaskState `json:"task"`
}

func writeJSONIndented(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create delivery dir: %w", err)
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal delivery: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return fmt.Errorf("write delivery temp: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("rename delivery: %w", err)
	}
	return nil
}

// DeliverRecovery writes validated recovered state to a JSON file. It is only
// called after the checksum check has passed.
func DeliverRecovery(path string, snap *memory.Snapshot, checkpoint string, at time.Time) error {
	report := RecoveryReport{
		RecoveredAt:   at,
		Checkpoint:    checkpoint,
		Validated:     true,
		SchemaVersion: memory.SchemaVersion,
	}
	if snap != nil {
		report.TaskCount = len(snap.Tasks)
		report.Tombstones = len(snap.Tombstones)
		for _, task := range snap.Tasks {
			report.Tasks = append(report.Tasks, task)
		}
		report.Note = "recovered data passed checksum validation and was delivered"
	} else {
		report.Note = "no prior checkpoint found; started with empty memory"
	}
	return writeJSONIndented(path, report)
}

// DeliverArchive appends an archived (swept) task snapshot to a JSON array.
func DeliverArchive(path string, tasks []*memory.TaskState, at time.Time) error {
	if len(tasks) == 0 {
		return nil
	}
	delivered := make([]DeliveredTask, 0, len(tasks))
	for _, task := range tasks {
		delivered = append(delivered, DeliveredTask{
			DeliveredAt: at,
			Reason:      "retention sweep after task completion",
			Task:        task,
		})
	}

	var existing []DeliveredTask
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &existing)
	}
	existing = append(existing, delivered...)
	return writeJSONIndented(path, existing)
}
