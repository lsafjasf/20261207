package model

import "time"

const (
	MemoryActive       = "active"
	MemoryDeleted      = "deleted"
	MemoryPendingPurge = "pending_purge"

	RefActive   = "active"
	RefOrphaned = "orphaned"
	RefPurged   = "purged"

	ReceiptSucceeded = "succeeded"
	ReceiptPartial   = "partial"
	ReceiptBlocked   = "blocked"
	ReceiptFailed    = "failed"
	ReceiptPending   = "pending"

	PurgePending  = "pending"
	PurgeFailed   = "failed"
	PurgeComplete = "complete"

	TaskRunning       = "running"
	TaskAwaiting      = "awaiting_reconfirmation"
	TaskCompleted     = "completed"
	TaskStopped       = "stopped"
	TaskRunningBackup = "running"
)

// Memory is a long-term memory record. OriginKey identifies the content that an
// old session or import package would try to regenerate.
type Memory struct {
	ID            string     `json:"id"`
	Kind          string     `json:"kind"`
	Content       string     `json:"content"`
	SessionID     string     `json:"session_id,omitempty"`
	PackageID     string     `json:"package_id,omitempty"`
	Version       int        `json:"version"`
	Status        string     `json:"status"`
	DerivedFrom   []string   `json:"derived_from,omitempty"`
	OriginKey     string     `json:"origin_key,omitempty"`
	OriginSource  string     `json:"origin_source,omitempty"`
	OriginVersion int        `json:"origin_version,omitempty"`
	CapturedAt    *time.Time `json:"captured_at,omitempty"`
	ContentSource string     `json:"content_source,omitempty"`
	Expired       bool       `json:"expired,omitempty"`
	ExpiredAt     *time.Time `json:"expired_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	DeletedAt     *time.Time `json:"deleted_at,omitempty"`
}

// DerivedReference records a summary, cache, session projection, or import
// projection that depends on a source memory.
type DerivedReference struct {
	ID                   string    `json:"id"`
	SourceMemoryID       string    `json:"source_memory_id"`
	DerivedMemoryID      string    `json:"derived_memory_id,omitempty"`
	Kind                 string    `json:"kind"`
	Path                 string    `json:"path"`
	Version              int       `json:"version"`
	Status               string    `json:"status"`
	LockedByTask         string    `json:"locked_by_task,omitempty"`
	BlockedByTombstoneID string    `json:"blocked_by_tombstone_id,omitempty"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

// PurgeScope is persisted on tombstones and purge deliveries so a purge can be
// retried long after the request that created it.
type PurgeScope struct {
	MemoryIDs      []string `json:"memory_ids,omitempty"`
	SessionIDs     []string `json:"session_ids,omitempty"`
	PackageIDs     []string `json:"package_ids,omitempty"`
	IncludeDerived bool     `json:"include_derived,omitempty"`
	All            bool     `json:"all,omitempty"`
}

func (s PurgeScope) CoversMemory(id string) bool {
	if s.All {
		return true
	}
	for _, candidate := range s.MemoryIDs {
		if candidate == id {
			return true
		}
	}
	return false
}

// Tombstone permanently blocks a deleted memory and every derived reference
// that could resurrect it.
type Tombstone struct {
	ID                   string     `json:"id"`
	MemoryID             string     `json:"memory_id"`
	DeletedMemoryVersion int        `json:"deleted_memory_version"`
	OriginKeys           []string   `json:"origin_keys,omitempty"`
	Scope                PurgeScope `json:"scope"`
	Operator             string     `json:"operator"`
	Reason               string     `json:"reason"`
	DeletedAt            time.Time  `json:"deleted_at"`
	RootTombstoneID      string     `json:"root_tombstone_id,omitempty"`
	Cascade              bool       `json:"cascade,omitempty"`
	ReceiptID            string     `json:"receipt_id"`
	PurgeID              string     `json:"purge_id"`
	ReferenceIDs         []string   `json:"reference_ids,omitempty"`
	SnapshotID           string     `json:"snapshot_id"`
	SupersededBackups    []string   `json:"superseded_backups,omitempty"`
}

// BlockedLocation is the exact JSON location that a versioned receipt points at
// when an operation is blocked.
type BlockedLocation struct {
	Kind        string `json:"kind"`
	ID          string `json:"id"`
	Path        string `json:"path"`
	Field       string `json:"field,omitempty"`
	MemoryID    string `json:"memory_id,omitempty"`
	ReferenceID string `json:"reference_id,omitempty"`
	SessionID   string `json:"session_id,omitempty"`
	PackageID   string `json:"package_id,omitempty"`
	BackupID    string `json:"backup_id,omitempty"`
	TaskID      string `json:"task_id,omitempty"`
	Version     int    `json:"version,omitempty"`
	Reason      string `json:"reason"`
	Detail      string `json:"detail"`
}

// Receipt is an append-only, versioned processing receipt. BlockedAt is the
// first blocking location; Blocks contains every blocking location found.
type Receipt struct {
	ID               string            `json:"id"`
	Version          int64             `json:"version"`
	Operation        string            `json:"operation"`
	Status           string            `json:"status"`
	ProcessingStatus string            `json:"processing_status"`
	Scope            PurgeScope        `json:"scope"`
	Operator         string            `json:"operator"`
	MemoryIDs        []string          `json:"memory_ids,omitempty"`
	TombstoneIDs     []string          `json:"tombstone_ids,omitempty"`
	PurgeID          string            `json:"purge_id,omitempty"`
	RestoreID        string            `json:"restore_id,omitempty"`
	BackupID         string            `json:"backup_id,omitempty"`
	BlockedAt        *BlockedLocation  `json:"blocked_at,omitempty"`
	Blocks           []BlockedLocation `json:"blocks,omitempty"`
	DeliveryPath     string            `json:"delivery_path,omitempty"`
	CreatedAt        time.Time         `json:"created_at"`
	Detail           string            `json:"detail,omitempty"`
}
