// Package model defines the domain types for the preference-correction
// cache impact service. All records that must survive a process restart
// are serialised as JSON files by the store package.
package model

import "time"

// Decision values produced while reconciling the reference graph after a
// preference correction.
const (
	DecisionUpdated         = "updated"          // unlocked object recomputed from the new preference
	DecisionUnchanged       = "unchanged"        // recomputation produced identical content
	DecisionSkippedLocked   = "skipped_locked"   // protected by an active resource lease
	DecisionRetainedHistory = "retained_history" // already-sent/frozen result, append-only history
	DecisionPending         = "pending_recompute"
)

// Pending item lifecycle states.
const (
	PendingStatusOpen     = "open"
	PendingStatusResolved = "resolved"
)

// Lock/lease record statuses.
const (
	LockStatusActive   = "active"
	LockStatusReleased = "released"
	LockStatusExpired  = "expired"
)

// Preference is the current value of one corrected user preference key.
type Preference struct {
	UserID    string    `json:"user_id"`
	Key       string    `json:"key"`
	Value     string    `json:"value"`
	Version   int       `json:"version"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Object is a managed node in the reference graph: a summary, a
// recommendation, a cache entry, a digest bundle or a delivery receipt.
type Object struct {
	ID             string    `json:"id"`
	Kind           string    `json:"kind"`
	Label          string    `json:"label"`
	Content        string    `json:"content"`
	ContentVersion int       `json:"content_version"`
	InputVersion   int       `json:"input_version"`
	Status         string    `json:"status"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// Lock is a resource lease protecting an object from automatic rewrite.
// LockedContent preserves the old value the lock was acquired on.
type Lock struct {
	ID                   string     `json:"id"`
	ObjectID             string     `json:"object_id"`
	Owner                string     `json:"owner"`
	Reason               string     `json:"reason"`
	AcquiredAt           time.Time  `json:"acquired_at"`
	ExpiresAt            time.Time  `json:"expires_at"`
	RevokedAt            *time.Time `json:"revoked_at,omitempty"`
	Status               string     `json:"status"`
	LockedContent        string     `json:"locked_content"`
	LockedContentVersion int        `json:"locked_content_version"`
}

// Active reports whether the lease currently protects the object.
func (l Lock) Active(now time.Time) bool {
	return l.RevokedAt == nil && l.Status != LockStatusReleased && now.Before(l.ExpiresAt)
}

// Correction records one preference correction. The old value and version
// are retained forever alongside the new value.
type Correction struct {
	ID              string    `json:"id"`
	Seq             int       `json:"seq"`
	UserID          string    `json:"user_id"`
	PreferenceKey   string    `json:"preference_key"`
	FromVersion     int       `json:"from_version"`
	ToVersion       int       `json:"to_version"`
	OldValue        string    `json:"old_value"`
	NewValue        string    `json:"new_value"`
	Reason          string    `json:"reason"`
	Operator        string    `json:"operator"`
	CreatedAt       time.Time `json:"created_at"`
	RollbackPointID string    `json:"rollback_point_id"`
	ReportID        string    `json:"report_id"`
}

// ObjectSnapshot is the old value of one object captured in a rollback point.
type ObjectSnapshot struct {
	Content        string `json:"content"`
	ContentVersion int    `json:"content_version"`
	Status         string `json:"status"`
}

// RollbackPoint freezes the old preference value and every affected object
// before a correction is applied.
type RollbackPoint struct {
	ID                string                    `json:"id"`
	CorrectionID      string                    `json:"correction_id"`
	Seq               int                       `json:"seq"`
	CreatedAt         time.Time                 `json:"created_at"`
	ExecutedAt        *time.Time                `json:"executed_at,omitempty"`
	PreferenceKey     string                    `json:"preference_key"`
	PreferenceVersion int                       `json:"preference_version"`
	PreferenceValue   string                    `json:"preference_value"`
	ObjectSnapshots   map[string]ObjectSnapshot `json:"object_snapshots"`
}

// HistoryEvent is an append-only record. Sent results are never mutated or
// rewritten by later preference corrections.
type HistoryEvent struct {
	ID       string         `json:"id"`
	Seq      int            `json:"seq"`
	At       time.Time      `json:"at"`
	Type     string         `json:"type"`
	ObjectID string         `json:"object_id,omitempty"`
	Summary  string         `json:"summary"`
	Payload  map[string]any `json:"payload,omitempty"`
}

// Execution retains one attempt of a recomputation, including failures.
type Execution struct {
	Attempt        int       `json:"attempt"`
	At             time.Time `json:"at"`
	OK             bool      `json:"ok"`
	Error          string    `json:"error,omitempty"`
	OutputVersion  int       `json:"output_version,omitempty"`
	ContentPreview string    `json:"content_preview,omitempty"`
}

// PendingItem is an exception item kept in the pending-recompute list with
// its full execution history so it can be retried.
type PendingItem struct {
	ID            string      `json:"id"`
	ObjectID      string      `json:"object_id"`
	PreferenceKey string      `json:"preference_key"`
	GraphPath     []string    `json:"graph_path"`
	Reason        string      `json:"reason"`
	Attempts      int         `json:"attempts"`
	Status        string      `json:"status"`
	LastError     string      `json:"last_error,omitempty"`
	CreatedAt     time.Time   `json:"created_at"`
	UpdatedAt     time.Time   `json:"updated_at"`
	Executions    []Execution `json:"executions"`
}

// LeaseCheck is the verified lease scope attached to a diff entry.
type LeaseCheck struct {
	LockID     string    `json:"lock_id"`
	ObjectID   string    `json:"object_id"`
	Owner      string    `json:"owner"`
	Status     string    `json:"status"`
	AcquiredAt time.Time `json:"acquired_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	Active     bool      `json:"active"`
}

// DiffEntry is one object's position in the correction diff scope.
type DiffEntry struct {
	ObjectID      string      `json:"object_id"`
	Kind          string      `json:"kind"`
	Label         string      `json:"label"`
	Depth         int         `json:"depth"`
	GraphPath     []string    `json:"graph_path"`
	OldContent    string      `json:"old_content"`
	NewContent    string      `json:"new_content,omitempty"`
	CandidateNote string      `json:"candidate_note,omitempty"`
	OldVersion    int         `json:"old_version"`
	NewVersion    int         `json:"new_version,omitempty"`
	Decision      string      `json:"decision"`
	Reason        string      `json:"reason"`
	Error         string      `json:"error,omitempty"`
	Lock          *LeaseCheck `json:"lock,omitempty"`
}

// ReconcileReport is the verified diff scope and lease audit for a correction.
type ReconcileReport struct {
	ID               string         `json:"id"`
	Seq              int            `json:"seq"`
	CorrectionID     string         `json:"correction_id"`
	At               time.Time      `json:"at"`
	UserID           string         `json:"user_id"`
	PreferenceKey    string         `json:"preference_key"`
	RootPreferenceID string         `json:"root_preference_id"`
	OldValue         string         `json:"old_value"`
	NewValue         string         `json:"new_value"`
	TotalAffected    int            `json:"total_affected"`
	Counts           map[string]int `json:"counts"`
	Entries          []DiffEntry    `json:"entries"`
	LeaseChecks      []LeaseCheck   `json:"lease_checks"`
}
