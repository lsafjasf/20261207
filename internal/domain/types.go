// Package domain defines the review-gated long-term preference model.
package domain

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// SchemaVersion identifies the persisted state format.
const SchemaVersion = 1

// Sensitivity levels determine which human review queue receives a candidate.
const (
	SensitivityLow    = "low"
	SensitivityMedium = "medium"
	SensitivityHigh   = "high"
)

// Review queues are kept separate so reviewers can apply the appropriate
// scrutiny to each sensitivity level.
const (
	QueueLow    = "low_sensitivity"
	QueueMedium = "medium_sensitivity"
	QueueHigh   = "high_sensitivity"
)

// Candidate lifecycle states.
const (
	CandidatePending     = "pending_review"
	CandidateApproved    = "approved"
	CandidateRejected    = "rejected"
	CandidateInvalidated = "invalidated"
)

// Review decisions accepted by the service.
const (
	DecisionApprove = "approve"
	DecisionReject  = "reject"
)

// Quarantine verification states.
const (
	QuarantineNeedsVerification = "needs_verification"
	QuarantineVerified          = "verified"
)

// SourceRef records where a preference came from. Source and purpose remain
// top-level fields on every reviewer-facing response.
type SourceRef struct {
	Kind    string `json:"kind"`
	Ref     string `json:"ref"`
	Excerpt string `json:"excerpt,omitempty"`
}

// UnmarshalJSON accepts either a source object or a plain source string.
func (s *SourceRef) UnmarshalJSON(raw []byte) error {
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		s.Kind = strings.TrimSpace(text)
		return nil
	}
	type sourceAlias SourceRef
	var value sourceAlias
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	*s = SourceRef(value)
	return nil
}

// ReviewRecord retains the human decision that authorized or blocked a write.
type ReviewRecord struct {
	ID          string    `json:"id"`
	CandidateID string    `json:"candidate_id"`
	ReviewerID  string    `json:"reviewer_id"`
	Decision    string    `json:"decision"`
	Comment     string    `json:"comment"`
	ExpiresAt   time.Time `json:"expires_at,omitzero"`
	Queue       string    `json:"queue"`
	DecidedAt   time.Time `json:"decided_at"`
}

// Candidate is a proposed preference awaiting human review.
type Candidate struct {
	ID              string    `json:"id"`
	UserID          string    `json:"user_id"`
	MemoryKey       string    `json:"memory_key"`
	Content         string    `json:"content"`
	Source          SourceRef `json:"source"`
	Purpose         string    `json:"purpose"`
	Sensitivity     string    `json:"sensitivity"`
	Queue           string    `json:"queue"`
	Ambiguous       bool      `json:"ambiguous"`
	AmbiguityReason string    `json:"ambiguity_reason,omitempty"`
	BaseVersion     int       `json:"base_version"`
	Status          string    `json:"status"`
	ReviewID        string    `json:"review_id,omitempty"`
	ReviewComment   string    `json:"review_comment,omitempty"`
	ExpiresAt       time.Time `json:"expires_at,omitzero"`
	QuarantineID    string    `json:"quarantine_id,omitempty"`
	InvalidatedBy   string    `json:"invalidated_by,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// Memory is the single active long-term preference for a user and memory key.
type Memory struct {
	UserID      string       `json:"user_id"`
	MemoryKey   string       `json:"memory_key"`
	Content     string       `json:"content"`
	Version     int          `json:"version"`
	CandidateID string       `json:"candidate_id"`
	Source      SourceRef    `json:"source"`
	Purpose     string       `json:"purpose"`
	Sensitivity string       `json:"sensitivity"`
	Review      ReviewRecord `json:"review"`
	ExpiresAt   time.Time    `json:"expires_at,omitzero"`
	UpdatedAt   time.Time    `json:"updated_at"`
}

// ReviewItem is the reviewer-facing projection. Source and purpose are
// intentionally top-level so clients cannot accidentally hide them.
type ReviewItem struct {
	ID              string    `json:"id"`
	CandidateID     string    `json:"candidate_id"`
	UserID          string    `json:"user_id"`
	MemoryKey       string    `json:"memory_key"`
	Content         string    `json:"content"`
	Source          SourceRef `json:"source"`
	Purpose         string    `json:"purpose"`
	Sensitivity     string    `json:"sensitivity"`
	Queue           string    `json:"queue"`
	Ambiguous       bool      `json:"ambiguous"`
	AmbiguityReason string    `json:"ambiguity_reason,omitempty"`
	BaseVersion     int       `json:"base_version"`
	Status          string    `json:"status"`
	ReviewID        string    `json:"review_id,omitempty"`
	ReviewComment   string    `json:"review_comment,omitempty"`
	ExpiresAt       time.Time `json:"expires_at,omitzero"`
	QuarantineID    string    `json:"quarantine_id,omitempty"`
	InvalidatedBy   string    `json:"invalidated_by,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

// DiffScope describes exactly what a quarantined candidate would change.
type DiffScope struct {
	Kind            string   `json:"kind"`
	BaselineVersion int      `json:"baseline_version"`
	BaselineContent string   `json:"baseline_content,omitempty"`
	ChangedFields   []string `json:"changed_fields"`
	ChangeStart     int      `json:"change_start"`
	ChangeEnd       int      `json:"change_end"`
}

// Quarantine keeps rejected preferences out of long-term memory until both
// their source and the scope of their difference have been verified.
type Quarantine struct {
	ID               string    `json:"id"`
	CandidateID      string    `json:"candidate_id"`
	ReviewID         string    `json:"review_id"`
	UserID           string    `json:"user_id"`
	MemoryKey        string    `json:"memory_key"`
	Content          string    `json:"content"`
	Source           SourceRef `json:"source"`
	Purpose          string    `json:"purpose"`
	Reason           string    `json:"reason"`
	DiffScope        DiffScope `json:"diff_scope"`
	Status           string    `json:"status"`
	SourceVerified   bool      `json:"source_verified"`
	DiffVerified     bool      `json:"diff_verified"`
	VerificationNote string    `json:"verification_note,omitempty"`
	VerifiedBy       string    `json:"verified_by,omitempty"`
	VerifiedAt       time.Time `json:"verified_at,omitzero"`
	CreatedAt        time.Time `json:"created_at"`
}

// ArchiveRecord is appended to archive.json. Memory-version records preserve
// the superseded review comment and validity period under explicit old-value
// keys and carry the complete superseded version.
type ArchiveRecord struct {
	ID                     string    `json:"id"`
	RecordType             string    `json:"record_type"`
	CandidateID            string    `json:"candidate_id"`
	UserID                 string    `json:"user_id"`
	MemoryKey              string    `json:"memory_key"`
	Version                int       `json:"version"`
	Reason                 string    `json:"reason"`
	Source                 SourceRef `json:"source"`
	Purpose                string    `json:"purpose"`
	ReviewComment          string    `json:"review_comment,omitempty"`
	ExpiresAt              time.Time `json:"expires_at,omitzero"`
	PreviousReviewComment  string    `json:"previous_review_comment,omitempty"`
	PreviousExpiresAt      time.Time `json:"previous_expires_at,omitzero"`
	PreservedReviewComment string    `json:"preserved_review_comment,omitempty"`
	PreservedExpiresAt     time.Time `json:"preserved_expires_at,omitzero"`
	Memory                 *Memory   `json:"memory,omitempty"`
	At                     time.Time `json:"at"`
}

// Event is an append-only audit entry for the review workflow.
type Event struct {
	ID          string    `json:"id"`
	Type        string    `json:"type"`
	CandidateID string    `json:"candidate_id,omitempty"`
	ReviewerID  string    `json:"reviewer_id,omitempty"`
	Detail      string    `json:"detail,omitempty"`
	At          time.Time `json:"at"`
}

// State is the root persisted object.
type State struct {
	SchemaVersion int                      `json:"schema_version"`
	NextSequence  uint64                   `json:"next_sequence"`
	Candidates    map[string]*Candidate    `json:"candidates"`
	Memories      map[string]*Memory       `json:"memories"`
	Reviews       map[string]*ReviewRecord `json:"reviews"`
	Quarantines   map[string]*Quarantine   `json:"quarantines"`
	Events        []Event                  `json:"events"`
	MockCursor    int                      `json:"mock_cursor"`
}

// NormalizeSensitivity accepts common spellings and returns a canonical level.
func NormalizeSensitivity(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case SensitivityLow, "1":
		return SensitivityLow, nil
	case SensitivityMedium, "2", "sensitive":
		return SensitivityMedium, nil
	case SensitivityHigh, "3", "critical":
		return SensitivityHigh, nil
	default:
		return "", fmt.Errorf("sensitivity must be low, medium, or high")
	}
}

// QueueForSensitivity is the single routing table for human review.
func QueueForSensitivity(sensitivity string) string {
	switch sensitivity {
	case SensitivityHigh:
		return QueueHigh
	case SensitivityMedium:
		return QueueMedium
	default:
		return QueueLow
	}
}

// NormalizeQueue accepts a queue name or a sensitivity alias for filtering.
func NormalizeQueue(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "all":
		return ""
	case SensitivityLow, QueueLow:
		return QueueLow
	case SensitivityMedium, QueueMedium, "sensitive":
		return QueueMedium
	case SensitivityHigh, QueueHigh, "critical":
		return QueueHigh
	default:
		return strings.TrimSpace(value)
	}
}

// MemoryID returns the stable identity of a long-term preference slot.
func MemoryID(userID, memoryKey string) string {
	return userID + "\x00" + memoryKey
}

// NewState returns a fully initialized empty state.
func NewState() *State {
	return &State{
		SchemaVersion: SchemaVersion,
		NextSequence:  1,
		Candidates:    map[string]*Candidate{},
		Memories:      map[string]*Memory{},
		Reviews:       map[string]*ReviewRecord{},
		Quarantines:   map[string]*Quarantine{},
		Events:        []Event{},
	}
}
