package domain

import "time"

const (
	ServiceVersion = "0.1.0"
	SchemaVersion  = "1"
)

type SourceStatus string

const (
	SourceActive  SourceStatus = "active"
	SourceDeleted SourceStatus = "deleted"
)

// Source is the originating document or system that a memory was extracted
// from. A deleted source stays in the JSON history so traces remain readable.
type Source struct {
	ID           string       `json:"id"`
	Name         string       `json:"name"`
	URI          string       `json:"uri,omitempty"`
	Status       SourceStatus `json:"status"`
	CreatedAt    time.Time    `json:"created_at"`
	DeletedAt    *time.Time   `json:"deleted_at,omitempty"`
	DeletedBy    string       `json:"deleted_by,omitempty"`
	DeleteReason string       `json:"delete_reason,omitempty"`
}

type MemoryStatus string

const (
	MemoryActive  MemoryStatus = "active"
	MemoryRevoked MemoryStatus = "revoked"
)

// Memory is a reusable fact. ConflictGroup groups memories that describe the
// same topic with incompatible values. Such memories are surfaced together and
// never silently collapsed into one.
type Memory struct {
	ID            string       `json:"id"`
	SourceID      string       `json:"source_id"`
	Topic         string       `json:"topic"`
	Content       string       `json:"content"`
	Keywords      []string     `json:"keywords"`
	ConflictGroup string       `json:"conflict_group,omitempty"`
	AdoptedReason string       `json:"adopted_reason"`
	Status        MemoryStatus `json:"status"`
	Version       int          `json:"version"`
	CreatedAt     time.Time    `json:"created_at"`
	RevokedAt     *time.Time   `json:"revoked_at,omitempty"`
	RevokedBy     string       `json:"revoked_by,omitempty"`
	RevokeReason  string       `json:"revoke_reason,omitempty"`
}

type LeaseStatus string

const (
	LeaseActive   LeaseStatus = "active"
	LeaseReleased LeaseStatus = "released"
	LeaseExpired  LeaseStatus = "expired"
)

// Lease protects an answer while it is being generated or reviewed. Source
// deletion and regeneration preserve the lease identity instead of taking a
// fresh implicit lock.
type Lease struct {
	ID            string      `json:"id"`
	Resource      string      `json:"resource"`
	Holder        string      `json:"holder"`
	Scope         string      `json:"scope"`
	Status        LeaseStatus `json:"status"`
	IssuedAt      time.Time   `json:"issued_at"`
	ExpiresAt     time.Time   `json:"expires_at"`
	ReleasedAt    *time.Time  `json:"released_at,omitempty"`
	ReleasedBy    string      `json:"released_by,omitempty"`
	ReleaseReason string      `json:"release_reason,omitempty"`
}

func (l *Lease) ActiveAt(t time.Time) bool {
	return l != nil && l.Status == LeaseActive && t.Before(l.ExpiresAt)
}

type Span struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// Binding is the core attribution record: one memory, one generated sentence,
// and the reason that memory was adopted. The segment index and span make the
// influence explicit instead of merely attaching a citation blob.
type Binding struct {
	ID              string   `json:"id"`
	SentenceID      string   `json:"sentence_id"`
	MemoryID        string   `json:"memory_id"`
	SourceID        string   `json:"source_id"`
	Reason          string   `json:"reason"`
	Score           int      `json:"score"`
	MatchedKeywords []string `json:"matched_keywords"`
	ConflictGroup   string   `json:"conflict_group,omitempty"`
	SegmentIndex    int      `json:"segment_index"`
	AffectedSpan    Span     `json:"affected_span"`
}

type SentenceStatus string

const (
	SentencePending   SentenceStatus = "pending"
	SentenceConfirmed SentenceStatus = "confirmed"
	SentenceRejected  SentenceStatus = "rejected"
	SentenceInvalid   SentenceStatus = "invalid"
)

type ProcessingState string

const (
	ProcessingGenerated        ProcessingState = "generated"
	ProcessingReviewing        ProcessingState = "reviewing"
	ProcessingConfirmed        ProcessingState = "confirmed"
	ProcessingRejected         ProcessingState = "rejected"
	ProcessingInvalidated      ProcessingState = "invalidated"
	ProcessingRegenerated      ProcessingState = "regenerated"
	ProcessingNeedsReview      ProcessingState = "regenerated_needs_review"
	ProcessingRegenerationFail ProcessingState = "regeneration_failed"
)

// Sentence is a generated segment. Bindings point back to every memory that
// influenced it; a conflicting topic may produce several candidate sentences.
type Sentence struct {
	ID              string          `json:"id"`
	SegmentIndex    int             `json:"segment_index"`
	Text            string          `json:"text"`
	Status          SentenceStatus  `json:"status"`
	ProcessingState ProcessingState `json:"processing_state"`
	Caller          string          `json:"caller"`
	Revision        int             `json:"revision"`
	Bindings        []Binding       `json:"bindings"`
	InvalidReason   string          `json:"invalid_reason,omitempty"`
	ConfirmedAt     *time.Time      `json:"confirmed_at,omitempty"`
	ConfirmedBy     string          `json:"confirmed_by,omitempty"`
	ConfirmNote     string          `json:"confirm_note,omitempty"`
	RejectedAt      *time.Time      `json:"rejected_at,omitempty"`
	RejectedBy      string          `json:"rejected_by,omitempty"`
	RejectReason    string          `json:"reject_reason,omitempty"`
	PreviousText    string          `json:"previous_text,omitempty"`
	Regenerations   []string        `json:"regenerations,omitempty"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

type AnswerStatus string

const (
	AnswerGenerated   AnswerStatus = "generated"
	AnswerReviewing   AnswerStatus = "reviewing"
	AnswerConfirmed   AnswerStatus = "confirmed"
	AnswerInvalidated AnswerStatus = "invalidated"
	AnswerNeedsReview AnswerStatus = "needs_review"
)

type Conflict struct {
	ID                 string    `json:"id"`
	Group              string    `json:"group"`
	Topic              string    `json:"topic"`
	MemoryIDs          []string  `json:"memory_ids"`
	SentenceIDs        []string  `json:"sentence_ids"`
	Reason             string    `json:"reason"`
	ResolvedSentenceID string    `json:"resolved_sentence_id,omitempty"`
	ResolvedMemoryID   string    `json:"resolved_memory_id,omitempty"`
	DetectedAt         time.Time `json:"detected_at"`
}

type Answer struct {
	ID              string          `json:"id"`
	Question        string          `json:"question"`
	Caller          string          `json:"caller"`
	Status          AnswerStatus    `json:"status"`
	ProcessingState ProcessingState `json:"processing_state"`
	Resource        string          `json:"resource"`
	LeaseID         string          `json:"lease_id"`
	Sentences       []Sentence      `json:"sentences"`
	Conflicts       []Conflict      `json:"conflicts"`
	InvalidReason   string          `json:"invalid_reason,omitempty"`
	Revision        int             `json:"revision"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}
