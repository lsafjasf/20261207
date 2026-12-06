package memory

import (
	"encoding/json"
	"errors"
	"time"
)

// DomainError carries a stable machine-readable code plus a human message so
// the HTTP layer can map it to a status code and the replay can assert on it.
type DomainError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *DomainError) Error() string { return e.Code + ": " + e.Message }

// NewDomainError builds a domain error.
func NewDomainError(code, message string) *DomainError {
	return &DomainError{Code: code, Message: message}
}

// AsDomainError extracts a *DomainError from err, if present.
func AsDomainError(err error) (*DomainError, bool) {
	var de *DomainError
	if errors.As(err, &de) {
		return de, true
	}
	return nil, false
}

// Stable error codes.
const (
	CodeInvalidInput      = "invalid_input"
	CodeSessionDeleted    = "session_deleted"
	CodeSessionNotFound   = "session_not_found"
	CodeMemoryNotFound    = "memory_not_found"
	CodeConflictNotFound  = "conflict_not_found"
	CodeOperationNotFound = "operation_not_found"
	CodeBadToken          = "bad_confirmation_token"
	CodeOperationState    = "operation_state"
	CodeOperationExpired  = "operation_expired"
	CodeKindMismatch      = "kind_mismatch"
	CodeConflictNotOpen   = "conflict_not_open"
)

// Conflict records two contradictory summaries for the same topic and kind.
// Conflicts are never auto-resolved: an explicit confirmed operation decides
// which side becomes canonical.
type Conflict struct {
	ID             string     `json:"id"`
	Topic          string     `json:"topic"`
	Kind           Kind       `json:"kind"`
	Status         string     `json:"status"` // open | resolved
	CanonicalID    string     `json:"canonical_id"`
	CandidateID    string     `json:"candidate_id"`
	CanonicalText  string     `json:"canonical_text"`
	CandidateText  string     `json:"candidate_text"`
	CanonicalValue string     `json:"canonical_value,omitempty"`
	CandidateValue string     `json:"candidate_value,omitempty"`
	CandidateSess  string     `json:"candidate_session"`
	OpenedAt       time.Time  `json:"opened_at"`
	ResolvedAt     *time.Time `json:"resolved_at,omitempty"`
	Resolution     string     `json:"resolution,omitempty"` // keep_current | accept_candidate | merge
	ResolvedBy     string     `json:"resolved_by,omitempty"`
	OperationID    string     `json:"resolved_operation_id,omitempty"`
	CanonicalAfter string     `json:"canonical_after_text,omitempty"`
}

// Conflict resolutions.
const (
	ResolutionKeepCurrent     = "keep_current"
	ResolutionAcceptCandidate = "accept_candidate"
	ResolutionMerge           = "merge"
)

// OperationType enumerates the stepwise-confirmable operations.
type OperationType string

const (
	OpMerge           OperationType = "merge"
	OpSplit           OperationType = "split"
	OpPromote         OperationType = "promote"
	OpResolveConflict OperationType = "resolve_conflict"
)

// OperationStatus values.
const (
	OpStatusPending  = "pending"
	OpStatusApplied  = "applied"
	OpStatusCanceled = "canceled"
	OpStatusExpired  = "expired"
)

// SplitPart is one statement produced by splitting a bundled memory.
type SplitPart struct {
	Text  string `json:"text"`
	Kind  Kind   `json:"kind,omitempty"`
	Topic string `json:"topic,omitempty"`
	Value string `json:"value,omitempty"`
}

// OperationRequest is the intent submitted to the operation service.
type OperationRequest struct {
	Type OperationType `json:"type"`
	// Merge fields.
	MemoryIDs     []string `json:"memory_ids,omitempty"`
	CanonicalText string   `json:"canonical_text,omitempty"`
	// Split fields.
	MemoryID string      `json:"memory_id,omitempty"`
	Parts    []SplitPart `json:"parts,omitempty"`
	// Promote fields.
	TargetKind Kind `json:"target_kind,omitempty"`
	// Resolve-conflict fields.
	ConflictID string `json:"conflict_id,omitempty"`
	Resolution string `json:"resolution,omitempty"`
	MergedText string `json:"merged_text,omitempty"`
	// Common.
	Actor string `json:"actor,omitempty"`
}

// OperationPreview is the non-mutating plan shown before confirmation.
type OperationPreview struct {
	Title       string   `json:"title"`
	Lines       []string `json:"lines"`
	AffectedIDs []string `json:"affected_ids"`
	NewIDs      []string `json:"new_ids,omitempty"`
}

// OperationResult captures what a confirmed operation actually changed.
type OperationResult struct {
	AppliedAt   time.Time `json:"applied_at"`
	CanonicalID string    `json:"canonical_id,omitempty"`
	ConflictID  string    `json:"conflict_id,omitempty"`
	AffectedIDs []string  `json:"affected_ids"`
	NewIDs      []string  `json:"new_ids,omitempty"`
	Detail      string    `json:"detail"`
}

// OperationPlan is a staged, confirmable operation. Prepare returns it with a
// token; Confirm must present the same token before any mutation happens.
type OperationPlan struct {
	ID         string           `json:"id"`
	Type       OperationType    `json:"type"`
	Status     string           `json:"status"`
	Token      string           `json:"token"`
	Actor      string           `json:"actor,omitempty"`
	Request    OperationRequest `json:"request"`
	Preview    OperationPreview `json:"preview"`
	CreatedAt  time.Time        `json:"created_at"`
	ExpiresAt  time.Time        `json:"expires_at"`
	AppliedAt  *time.Time       `json:"applied_at,omitempty"`
	CanceledAt *time.Time       `json:"canceled_at,omitempty"`
	Result     *OperationResult `json:"result,omitempty"`
}

// HistoryEntry is one append-only version/audit record. Before/After hold
// full memory snapshots around a change when applicable.
type HistoryEntry struct {
	ID          string          `json:"id"`
	Seq         int             `json:"seq"`
	At          time.Time       `json:"at"`
	Type        string          `json:"type"`
	Summary     string          `json:"summary"`
	MemoryID    string          `json:"memory_id,omitempty"`
	Version     int             `json:"version,omitempty"`
	OperationID string          `json:"operation_id,omitempty"`
	SessionID   string          `json:"session_id,omitempty"`
	Before      json.RawMessage `json:"before,omitempty"`
	After       json.RawMessage `json:"after,omitempty"`
	Snapshot    *Snapshot       `json:"snapshot,omitempty"`
}

// FailureRecord is an audited ingestion/operation failure. The mock replay
// cross-checks these records against the expected failure manifest.
type FailureRecord struct {
	ID        string            `json:"id"`
	Seq       int               `json:"seq"`
	At        time.Time         `json:"at"`
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	SessionID string            `json:"session_id,omitempty"`
	Source    string            `json:"source,omitempty"`
	ItemID    string            `json:"item_id,omitempty"`
	Kind      Kind              `json:"kind,omitempty"`
	Detail    map[string]string `json:"detail,omitempty"`
}

// SessionInput is one session summary delivery.
type SessionInput struct {
	SessionID   string        `json:"session_id"`
	Source      string        `json:"source"`
	Label       string        `json:"label,omitempty"`
	GeneratedAt time.Time     `json:"generated_at"`
	Items       []SummaryItem `json:"items"`
}

// SummaryItem is one statement extracted from a session summary.
type SummaryItem struct {
	ItemID  string     `json:"item_id"`
	Kind    Kind       `json:"kind"`
	Text    string     `json:"text"`
	Topic   string     `json:"topic,omitempty"`
	Value   string     `json:"value,omitempty"`
	EventAt time.Time  `json:"event_at,omitempty"`
	DueAt   *time.Time `json:"due_at,omitempty"`
	Tags    []string   `json:"tags,omitempty"`
}

// DedupEvent describes one duplicate/novel item outcome.
type DedupEvent struct {
	ItemID      string `json:"item_id"`
	MemoryID    string `json:"memory_id"`
	Fingerprint string `json:"fingerprint"`
	Occurrences int    `json:"occurrences"`
	Repeated    bool   `json:"repeated"`   // content fingerprint matched an existing memory
	Idempotent  bool   `json:"idempotent"` // same (session,item) redelivered
}

// IngestResult summarizes one session merge.
type IngestResult struct {
	SessionID   string          `json:"session_id"`
	Accepted    int             `json:"accepted"`
	Created     []string        `json:"created"`
	Deduped     []DedupEvent    `json:"deduped"`
	Rejected    []FailureRecord `json:"rejected"`
	ConflictIDs []string        `json:"conflict_ids"`
}

// Filter selects memories for listing.
type Filter struct {
	Kind   Kind   `json:"kind,omitempty"`
	Status string `json:"status,omitempty"`
	Query  string `json:"query,omitempty"`
}

// Stats is the dashboard counters.
type Stats struct {
	Sessions          int `json:"sessions"`
	DeletedSessions   int `json:"deleted_sessions"`
	Memories          int `json:"memories"`
	LongTerm          int `json:"long_term"`
	Temporary         int `json:"temporary"`
	Active            int `json:"active"`
	Conflicted        int `json:"conflicted"`
	ConflictsOpen     int `json:"conflicts_open"`
	Operations        int `json:"operations"`
	OperationsApplied int `json:"operations_applied"`
	HistoryEntries    int `json:"history_entries"`
	Failures          int `json:"failures"`
	Snapshots         int `json:"snapshots"`
}
