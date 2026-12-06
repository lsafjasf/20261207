// Package memory holds the task-local working memory for long-running tasks.
// Facts survive across model turns through compacted checkpoints, while
// irrelevant ephemeral content is dropped instead of being carried forward.
package memory

import "time"

// SchemaVersion is the on-disk/in-memory state schema revision.
const SchemaVersion = 1

// Task lifecycle states.
const (
	StatusRunning  = "running"
	StatusComplete = "complete"
)

// Message kinds. Facts are the content worth remembering; noise is
// acknowledged but never carried into a compacted checkpoint.
const (
	KindFact  = "fact"
	KindNoise = "noise"
)

// Processing statuses recorded into the durable history.
const (
	StatusAccepted       = "accepted"
	StatusDuplicate      = "duplicate"
	StatusEphemeral      = "ephemeral"
	StatusLateRejected   = "late_rejected"
	StatusTaskCompleted  = "task_completed"
	StatusTombstoneSwept = "tombstone_swept"
)

// Message is one inbound item from a subtask or the local mock source.
type Message struct {
	MsgID   string `json:"msg_id"`
	TaskID  string `json:"task_id"`
	SubID   string `json:"sub_id"`
	Run     int    `json:"run"`
	Kind    string `json:"kind"`
	Content string `json:"content"`
	Source  string `json:"source"`
}

// SourceRef cites where a fact originated, attached to responses.
type SourceRef struct {
	MsgID  string `json:"msg_id"`
	Source string `json:"source"`
	Run    int    `json:"run"`
}

// Entry is a retained fact inside the working memory.
type Entry struct {
	MsgID   string    `json:"msg_id"`
	SubID   string    `json:"sub_id"`
	Run     int       `json:"run"`
	Content string    `json:"content"`
	Source  string    `json:"source"`
	AddedAt time.Time `json:"added_at"`
}

// Checkpoint is the compacted view of the working memory.
type Checkpoint struct {
	Sequence  int         `json:"sequence"`
	Summary   string      `json:"summary"`
	CreatedAt time.Time   `json:"created_at"`
	Sources   []SourceRef `json:"sources"`
}

// HistoryEvent records how every inbound message was handled.
type HistoryEvent struct {
	MsgID    string    `json:"msg_id"`
	TaskID   string    `json:"task_id"`
	SubID    string    `json:"sub_id"`
	Run      int       `json:"run"`
	Status   string    `json:"status"`
	Source   string    `json:"source"`
	At       time.Time `json:"at"`
	Detail   string    `json:"detail,omitempty"`
	Snapshot string    `json:"snapshot,omitempty"`
}

// Tombstone marks a task that completed and was swept out of memory.
// Late subtasks targeting the task are rejected rather than re-created.
type Tombstone struct {
	CompletedAt time.Time `json:"completed_at"`
	SweptAt     time.Time `json:"swept_at"`
	Run         int       `json:"run"`
}

// TaskState is the full persisted state for one task.
type TaskState struct {
	TaskID      string         `json:"task_id"`
	Status      string         `json:"status"`
	Run         int            `json:"run"`
	Entries     []Entry        `json:"entries"`
	Checkpoint  *Checkpoint    `json:"checkpoint,omitempty"`
	History     []HistoryEvent `json:"history"`
	CompletedAt time.Time      `json:"completed_at,omitempty"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

// Snapshot is the durable root object, versioned and checksummed on disk.
type Snapshot struct {
	SchemaVersion int                   `json:"schema_version"`
	GeneratedAt   time.Time             `json:"generated_at"`
	Tasks         map[string]*TaskState `json:"tasks"`
	Tombstones    map[string]Tombstone  `json:"tombstones"`
}

// Result describes the outcome of submitting one message.
type Result struct {
	Status        string
	Detail        string
	Task          *TaskState
	CompactionRan bool
}

// RetentionPolicy controls when completed tasks are swept from memory.
type RetentionPolicy struct {
	// RetainCompleted keeps a finished task in memory for this long so
	// observers can still query it; afterwards it is archived and tombstoned.
	RetainCompleted time.Duration
	// CompactionThreshold triggers a checkpoint when entries reach this size.
	CompactionThreshold int
	// MaxEntries caps the raw fact list retained after a compaction.
	MaxEntries int
}

// DefaultPolicy is used when no explicit policy is supplied.
func DefaultPolicy() RetentionPolicy {
	return RetentionPolicy{
		RetainCompleted:     time.Minute,
		CompactionThreshold: 5,
		MaxEntries:          3,
	}
}
