package model

import "time"

// Backup is a point-in-time import source. It may be older than a tombstone.
type Backup struct {
	ID         string             `json:"id"`
	Version    int                `json:"version"`
	CapturedAt time.Time          `json:"captured_at"`
	Memories   []Memory           `json:"memories"`
	References []DerivedReference `json:"references,omitempty"`
	Tasks      []Task             `json:"tasks,omitempty"`
}

type RestoreAllow struct {
	MemoryIDs      []string `json:"memory_ids,omitempty"`
	Kinds          []string `json:"kinds,omitempty"`
	SessionIDs     []string `json:"session_ids,omitempty"`
	PackageIDs     []string `json:"package_ids,omitempty"`
	TaskIDs        []string `json:"task_ids,omitempty"`
	IncludeDerived bool     `json:"include_derived,omitempty"`
}

type RestoreItem struct {
	Kind      string           `json:"kind"`
	ID        string           `json:"id"`
	Action    string           `json:"action"`
	Reason    string           `json:"reason,omitempty"`
	Path      string           `json:"path"`
	MemoryID  string           `json:"memory_id,omitempty"`
	Source    string           `json:"source,omitempty"`
	BlockedAt *BlockedLocation `json:"blocked_at,omitempty"`
}

// DifferenceScope is the durable explanation of what a restore changed,
// blocked, excluded, or intentionally left untouched.
type DifferenceScope struct {
	BackupID                   string   `json:"backup_id"`
	BackupVersion              int      `json:"backup_version"`
	MemoryIDs                  []string `json:"memory_ids,omitempty"`
	Kinds                      []string `json:"kinds,omitempty"`
	SessionIDs                 []string `json:"session_ids,omitempty"`
	PackageIDs                 []string `json:"package_ids,omitempty"`
	Added                      []string `json:"added,omitempty"`
	Updated                    []string `json:"updated,omitempty"`
	Unchanged                  []string `json:"unchanged,omitempty"`
	BlockedByTombstone         []string `json:"blocked_by_tombstone,omitempty"`
	ExcludedByScope            []string `json:"excluded_by_scope,omitempty"`
	ExpiredSummaries           []string `json:"expired_summaries,omitempty"`
	TasksNeedingReconfirmation []string `json:"tasks_needing_reconfirmation,omitempty"`
}

type RestorePlan struct {
	ID             string           `json:"id"`
	Version        int64            `json:"version"`
	BackupID       string           `json:"backup_id"`
	Operator       string           `json:"operator"`
	Allow          RestoreAllow     `json:"allow"`
	ConfirmedTasks []string         `json:"confirmed_tasks,omitempty"`
	Diff           DifferenceScope  `json:"diff"`
	Items          []RestoreItem    `json:"items"`
	BlockedAt      *BlockedLocation `json:"blocked_at,omitempty"`
	Expired        []ExpiredSummary `json:"expired_summaries,omitempty"`
	CreatedAt      time.Time        `json:"created_at"`
}

type RestoreRecord struct {
	ID                     string           `json:"id"`
	PlanID                 string           `json:"plan_id"`
	Version                int64            `json:"version"`
	BackupID               string           `json:"backup_id"`
	Operator               string           `json:"operator"`
	Status                 string           `json:"status"`
	Diff                   DifferenceScope  `json:"diff"`
	ReceiptID              string           `json:"receipt_id"`
	SnapshotID             string           `json:"snapshot_id"`
	RestoredMemoryIDs      []string         `json:"restored_memory_ids,omitempty"`
	RestoredReferenceIDs   []string         `json:"restored_reference_ids,omitempty"`
	RestoredTaskIDs        []string         `json:"restored_task_ids,omitempty"`
	ReconfirmationRequired []string         `json:"reconfirmation_required,omitempty"`
	BlockedAt              *BlockedLocation `json:"blocked_at,omitempty"`
	CreatedAt              time.Time        `json:"created_at"`
}

// HistorySnapshot is append-only. PreviousID links the audit trail.
type HistorySnapshot struct {
	ID                string            `json:"id"`
	Kind              string            `json:"kind"`
	Version           int64             `json:"version"`
	PreviousID        string            `json:"previous_id,omitempty"`
	Operator          string            `json:"operator"`
	Scope             PurgeScope        `json:"scope"`
	TombstoneIDs      []string          `json:"tombstone_ids,omitempty"`
	MemoryStatuses    map[string]string `json:"memory_statuses"`
	ReferenceStatuses map[string]string `json:"reference_statuses"`
	TaskStatuses      map[string]string `json:"task_statuses"`
	Diff              *DifferenceScope  `json:"diff,omitempty"`
	Status            string            `json:"status"`
	BeforeHash        string            `json:"before_hash,omitempty"`
	AfterHash         string            `json:"after_hash,omitempty"`
	RestoreID         string            `json:"restore_id,omitempty"`
	CreatedAt         time.Time         `json:"created_at"`
}

type RestoreResult struct {
	Plan       *RestorePlan   `json:"plan,omitempty"`
	Record     *RestoreRecord `json:"record"`
	Receipt    *Receipt       `json:"receipt"`
	SnapshotID string         `json:"snapshot_id"`
}
