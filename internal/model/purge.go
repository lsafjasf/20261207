package model

import "time"

// PurgeTarget is one object selected by a purge scope.
type PurgeTarget struct {
	ID           string `json:"id"`
	Kind         string `json:"kind"`
	MemoryID     string `json:"memory_id,omitempty"`
	LockedByTask string `json:"locked_by_task,omitempty"`
	Status       string `json:"status"`
}

type PurgeAttempt struct {
	Attempt int       `json:"attempt"`
	Version int64     `json:"version"`
	At      time.Time `json:"at"`
	OK      bool      `json:"ok"`
	Error   string    `json:"error,omitempty"`
}

type PurgeFailure struct {
	TargetID    string    `json:"target_id"`
	TargetKind  string    `json:"target_kind"`
	Error       string    `json:"error"`
	Attempts    int       `json:"attempts"`
	LastAttempt time.Time `json:"last_attempt"`
	Resolved    bool      `json:"resolved"`
}

type PurgeDeliveryRef struct {
	Version     int64     `json:"version"`
	Path        string    `json:"path"`
	Status      string    `json:"status"`
	DeliveredAt time.Time `json:"delivered_at"`
	SHA256      string    `json:"sha256,omitempty"`
}

// PurgeBatch records the scope and every attempt of a purge. Each attempt is
// delivered to a versioned JSON file under data/purges.
type PurgeBatch struct {
	ID             string             `json:"id"`
	Scope          PurgeScope         `json:"scope"`
	Operator       string             `json:"operator"`
	TombstoneIDs   []string           `json:"tombstone_ids,omitempty"`
	Targets        []PurgeTarget      `json:"targets"`
	Status         string             `json:"status"`
	Attempts       []PurgeAttempt     `json:"attempts"`
	Failures       []PurgeFailure     `json:"failures,omitempty"`
	Deliveries     []PurgeDeliveryRef `json:"deliveries,omitempty"`
	LatestDelivery *PurgeDeliveryRef  `json:"latest_delivery,omitempty"`
	ReceiptID      string             `json:"receipt_id"`
	CreatedAt      time.Time          `json:"created_at"`
	UpdatedAt      time.Time          `json:"updated_at"`
}

// PurgeDelivery is the payload written to each versioned JSON file.
type PurgeDelivery struct {
	Version          int64          `json:"version"`
	BatchID          string         `json:"batch_id"`
	ReceiptID        string         `json:"receipt_id"`
	Scope            PurgeScope     `json:"scope"`
	Operator         string         `json:"operator"`
	OriginalOperator string         `json:"original_operator,omitempty"`
	TombstoneIDs     []string       `json:"tombstone_ids,omitempty"`
	Attempt          PurgeAttempt   `json:"attempt"`
	Failures         []PurgeFailure `json:"failures,omitempty"`
	Status           string         `json:"status"`
	DeliveredAt      time.Time      `json:"delivered_at"`
}

type Task struct {
	ID             string     `json:"id"`
	Status         string     `json:"status"`
	SessionID      string     `json:"session_id,omitempty"`
	Caller         string     `json:"caller,omitempty"`
	SourceBackupID string     `json:"source_backup_id,omitempty"`
	ConfirmedBy    string     `json:"confirmed_by,omitempty"`
	ConfirmedAt    *time.Time `json:"confirmed_at,omitempty"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

type ExpiredSummary struct {
	ID        string    `json:"id"`
	Content   string    `json:"content"`
	Version   int       `json:"version"`
	ExpiredAt time.Time `json:"expired_at"`
	Source    string    `json:"source"`
	FetchedAt time.Time `json:"fetched_at"`
}
