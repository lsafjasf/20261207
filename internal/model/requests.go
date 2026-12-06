package model

import "time"

type MemoryInput struct {
	ID          string     `json:"id"`
	Kind        string     `json:"kind"`
	Content     string     `json:"content"`
	Version     int        `json:"version"`
	SessionID   string     `json:"session_id,omitempty"`
	PackageID   string     `json:"package_id,omitempty"`
	DerivedFrom []string   `json:"derived_from,omitempty"`
	OriginKey   string     `json:"origin_key,omitempty"`
	CapturedAt  *time.Time `json:"captured_at,omitempty"`
	ExpiredAt   *time.Time `json:"expired_at,omitempty"`
}

type CreateMemoryRequest struct {
	Operator string      `json:"operator"`
	Memory   MemoryInput `json:"memory"`
}

type ReferenceInput struct {
	ID              string `json:"id"`
	SourceMemoryID  string `json:"source_memory_id"`
	DerivedMemoryID string `json:"derived_memory_id,omitempty"`
	Kind            string `json:"kind"`
	Path            string `json:"path"`
	Version         int    `json:"version"`
	LockedByTask    string `json:"locked_by_task,omitempty"`
}

// IngestRequest covers both old-session replay and import-package ingestion.
type IngestRequest struct {
	Operator      string           `json:"operator"`
	Source        string           `json:"source"`
	SessionID     string           `json:"session_id,omitempty"`
	PackageID     string           `json:"package_id,omitempty"`
	OriginVersion int              `json:"origin_version,omitempty"`
	CapturedAt    time.Time        `json:"captured_at"`
	Memories      []MemoryInput    `json:"memories"`
	References    []ReferenceInput `json:"references,omitempty"`
}

type DeleteRequest struct {
	Operator       string     `json:"operator"`
	Reason         string     `json:"reason"`
	Scope          PurgeScope `json:"scope,omitempty"`
	IncludeDerived bool       `json:"include_derived"`
}

type RestoreRequest struct {
	BackupID       string       `json:"backup_id"`
	Operator       string       `json:"operator"`
	Allow          RestoreAllow `json:"allow,omitempty"`
	ConfirmedTasks []string     `json:"confirmed_tasks,omitempty"`
	PlanID         string       `json:"plan_id,omitempty"`
}

type RetryRequest struct {
	Operator string `json:"operator"`
}

type ConfirmTaskRequest struct {
	Operator string `json:"operator"`
	Reason   string `json:"reason,omitempty"`
}

type BackupRequest struct {
	ID         string           `json:"id"`
	Version    int              `json:"version"`
	CapturedAt time.Time        `json:"captured_at"`
	Memories   []MemoryInput    `json:"memories"`
	References []ReferenceInput `json:"references,omitempty"`
	Tasks      []Task           `json:"tasks,omitempty"`
}

type IngestResult struct {
	Receipt      *Receipt          `json:"receipt"`
	Accepted     []string          `json:"accepted"`
	Blocked      []BlockedLocation `json:"blocked,omitempty"`
	SkippedStale []string          `json:"skipped_stale,omitempty"`
	References   []string          `json:"references,omitempty"`
}

type DeleteResult struct {
	Receipt    *Receipt    `json:"receipt"`
	Tombstones []Tombstone `json:"tombstones"`
	Purge      *PurgeBatch `json:"purge"`
	SnapshotID string      `json:"snapshot_id"`
	Derived    []string    `json:"derived_memory_ids,omitempty"`
	References []string    `json:"reference_ids,omitempty"`
}

type PurgeRetryResult struct {
	Receipt *Receipt    `json:"receipt"`
	Purge   *PurgeBatch `json:"purge"`
}
