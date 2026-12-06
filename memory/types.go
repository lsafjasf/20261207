// Package memory implements a temporary-context lifecycle service.
//
// The store distinguishes three entry kinds:
//
//   - KindDraft:      task drafts, temporary context cleaned up on a
//     countdown after the owning task ends.
//   - KindExecution:  executions carrying run evidence, kept for an
//     explicit retention period.
//   - KindPreference: long-term user preferences, never auto-cleaned.
//
// Temporary entries are never promoted to long-term storage
// automatically; once the user leaves (task ends) drafts can only be
// extended by an explicit request or purged when the countdown fires.
package memory

import "time"

// Kind classifies stored entries.
type Kind string

const (
	KindDraft      Kind = "draft"      // temporary task draft
	KindExecution  Kind = "execution"  // execution with run evidence
	KindPreference Kind = "preference" // long-term preference
)

// Entry is a single stored item.
type Entry struct {
	ID        string        `json:"id"`
	TaskID    string        `json:"taskId"`
	Kind      Kind          `json:"kind"`
	Content   string        `json:"content"`
	Evidence  string        `json:"evidence,omitempty"` // run evidence, executions only
	Retention time.Duration `json:"retention,omitempty"`
	CreatedAt time.Time     `json:"createdAt"`
	ExpiresAt time.Time     `json:"expiresAt,omitempty"` // zero => permanent
}

// Expired reports whether the entry is past its expiry at t.
func (e Entry) Expired(t time.Time) bool {
	return !e.ExpiresAt.IsZero() && !t.Before(e.ExpiresAt)
}

// ExtensionRecord logs one approved retention-extension request.
type ExtensionRecord struct {
	EntryID     string        `json:"entryId"`
	TaskID      string        `json:"taskId"`
	RequestedBy string        `json:"requestedBy"`
	Added       time.Duration `json:"added"`
	OldExpiry   time.Time     `json:"oldExpiry"`
	NewExpiry   time.Time     `json:"newExpiry"`
	At          time.Time     `json:"at"`
}

// CleanupRecord logs one cleanup pass over a task.
type CleanupRecord struct {
	TaskID         string    `json:"taskId"`
	CleanedAt      time.Time `json:"cleanedAt"` // displayed cleanup time
	RemovedEntries []string  `json:"removedEntries"`
	Operator       string    `json:"operator"`
	PermissionOK   bool      `json:"permissionOk"`
	LeasesVerified bool      `json:"leasesVerified"`
}

// Event is a mock lifecycle event (interrupt / renewal).
type Event struct {
	Type   string    `json:"type"` // "interrupt" | "renewal"
	TaskID string    `json:"taskId"`
	At     time.Time `json:"at"`
	Detail string    `json:"detail,omitempty"`
}
