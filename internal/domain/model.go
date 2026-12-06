// Package domain defines the release change-note fact-chain model: source
// records (commits, incidents, rollbacks), note paragraphs, workflow state,
// withdrawals, deliveries and local-mock conflicts.
package domain

// Release workflow stages, advanced by the process-driven operation service.
const (
	StageDraft     = "draft"
	StageRecovered = "recovered"
	StageReviewing = "reviewing"
	StageOrdered   = "ordered"
	StageDelivered = "delivered"
)

// Paragraph review/processing states.
const (
	StateDraft            = "draft"
	StateApproved         = "approved"
	StateChangesRequested = "changes_requested"
	StateRejected         = "rejected"
	StateWithdrawn        = "withdrawn"
	StateRereview         = "rereview"
)

// Where a paragraph fact came from.
const (
	OriginRecovered = "recovered"
	OriginManual    = "manual"
	OriginSnapshot  = "snapshot"
)

// Source record kinds; sources are always associated with a release version.
const (
	SourceCommit   = "commit"
	SourceIncident = "incident"
	SourceRollback = "rollback"
	SourceRelease  = "release"
)

// Rollback lifecycle status.
const (
	RollbackActive  = "active"
	RollbackRevoked = "revoked"
)

type SourceRef struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

type TimelineEvent struct {
	At     string `json:"at"`
	Action string `json:"action"`
	Actor  string `json:"actor,omitempty"`
	Detail string `json:"detail,omitempty"`
}

type Release struct {
	Version     string `json:"version"`
	Title       string `json:"title"`
	Stage       string `json:"stage"`
	CreatedAt   string `json:"created_at"`
	PublishedAt string `json:"published_at,omitempty"`
	Note        string `json:"note,omitempty"`
	DeliveryRev int    `json:"delivery_revision,omitempty"`
	UpdatedAt   string `json:"updated_at,omitempty"`
}

type Commit struct {
	ID               string `json:"id"`
	Hash             string `json:"hash"`
	ReleaseVersion   string `json:"release_version"`
	Type             string `json:"type"`
	DedupKey         string `json:"dedup_key,omitempty"`
	Message          string `json:"message"`
	Author           string `json:"author"`
	CommittedAt      string `json:"committed_at"`
	LinkedIncidentID string `json:"linked_incident_id,omitempty"`
	LinkedRollbackID string `json:"linked_rollback_id,omitempty"`
}

type Incident struct {
	ID               string          `json:"id"`
	ReleaseVersion   string          `json:"release_version"`
	Title            string          `json:"title"`
	Summary          string          `json:"summary"`
	Severity         string          `json:"severity"`
	Status           string          `json:"status"`
	OpenedAt         string          `json:"opened_at"`
	ResolvedAt       string          `json:"resolved_at,omitempty"`
	AnnouncedRelease string          `json:"announced_release,omitempty"`
	RelatedCommitIDs []string        `json:"related_commit_ids"`
	RollbackID       string          `json:"rollback_id,omitempty"`
	Timeline         []TimelineEvent `json:"timeline"`
}

type Rollback struct {
	ID                 string          `json:"id"`
	ReleaseVersion     string          `json:"release_version"`
	IncidentID         string          `json:"incident_id"`
	RolledBackCommitID string          `json:"rolled_back_commit_id"`
	Reason             string          `json:"reason"`
	Status             string          `json:"status"`
	CreatedAt          string          `json:"created_at"`
	AppliedAt          string          `json:"applied_at,omitempty"`
	RevokedAt          string          `json:"revoked_at,omitempty"`
	RevokeReason       string          `json:"revoke_reason,omitempty"`
	Timeline           []TimelineEvent `json:"timeline"`
}

type ParagraphEvent struct {
	At      string `json:"at"`
	Action  string `json:"action"`
	Actor   string `json:"actor,omitempty"`
	From    string `json:"from,omitempty"`
	To      string `json:"to,omitempty"`
	Reason  string `json:"reason,omitempty"`
	EventID string `json:"event_id,omitempty"`
}

type Paragraph struct {
	ID             string           `json:"id"`
	ReleaseVersion string           `json:"release_version"`
	Section        string           `json:"section"`
	FactKey        string           `json:"fact_key"`
	DedupKey       string           `json:"dedup_key"`
	Title          string           `json:"title"`
	Text           string           `json:"text"`
	Origin         string           `json:"origin"`
	ExtraOrigins   []string         `json:"extra_origins,omitempty"`
	State          string           `json:"state"`
	Order          int              `json:"order"`
	SourceRefs     []SourceRef      `json:"source_refs"`
	SourceStatus   string           `json:"source_status,omitempty"`
	WithdrawalID   string           `json:"withdrawal_id,omitempty"`
	CreatedAt      string           `json:"created_at"`
	UpdatedAt      string           `json:"updated_at"`
	History        []ParagraphEvent `json:"history"`
}

type ManualSummary struct {
	ID             string      `json:"id"`
	ReleaseVersion string      `json:"release_version"`
	Author         string      `json:"author"`
	CreatedAt      string      `json:"created_at"`
	DedupKey       string      `json:"dedup_key"`
	Section        string      `json:"section"`
	Text           string      `json:"text"`
	SourceRefs     []SourceRef `json:"source_refs"`
}

type SnapshotParagraph struct {
	ID         string      `json:"id"`
	DedupKey   string      `json:"dedup_key"`
	Section    string      `json:"section"`
	Text       string      `json:"text"`
	SourceRefs []SourceRef `json:"source_refs"`
}

type PublishedSnapshot struct {
	ID             string              `json:"id"`
	ReleaseVersion string              `json:"release_version"`
	Kind           string              `json:"kind"`
	PublishedAt    string              `json:"published_at"`
	Source         string              `json:"source"`
	Note           string              `json:"note,omitempty"`
	Paragraphs     []SnapshotParagraph `json:"paragraphs"`
}

type Withdrawal struct {
	ID                   string   `json:"id"`
	ReleaseVersion       string   `json:"release_version"`
	TargetType           string   `json:"target_type"`
	TargetID             string   `json:"target_id"`
	Reason               string   `json:"reason"`
	Actor                string   `json:"actor"`
	At                   string   `json:"at"`
	AffectedParagraphIDs []string `json:"affected_paragraph_ids"`
}

type AuditEvent struct {
	ID             string `json:"id"`
	At             string `json:"at"`
	Actor          string `json:"actor,omitempty"`
	Action         string `json:"action"`
	ReleaseVersion string `json:"release_version,omitempty"`
	Target         string `json:"target,omitempty"`
	Detail         string `json:"detail,omitempty"`
}

type DedupReport struct {
	InputManual             int      `json:"input_manual"`
	InputSnapshot           int      `json:"input_snapshot"`
	RecoveredParagraphs     int      `json:"recovered_paragraphs"`
	DedupGroups             int      `json:"dedup_groups"`
	DuplicateEntriesRemoved int      `json:"duplicate_entries_removed"`
	NewParagraphsFromInputs int      `json:"new_paragraphs_from_inputs"`
	WithdrawnExcluded       int      `json:"withdrawn_excluded"`
	Keys                    []string `json:"keys"`
}

type NoteItem struct {
	Key          string      `json:"key"`
	ParagraphID  string      `json:"paragraph_id,omitempty"`
	Section      string      `json:"section"`
	Order        int         `json:"order"`
	Title        string      `json:"title,omitempty"`
	Text         string      `json:"text"`
	Origins      []string    `json:"origins"`
	ReviewState  string      `json:"review_state"`
	SourceStatus string      `json:"source_status,omitempty"`
	Sources      []SourceRef `json:"sources"`
}

type Delivery struct {
	ID                    string      `json:"id"`
	ReleaseVersion        string      `json:"release_version"`
	Revision              int         `json:"revision"`
	Actor                 string      `json:"actor,omitempty"`
	CreatedAt             string      `json:"created_at"`
	Stage                 string      `json:"stage"`
	ItemCount             int         `json:"item_count"`
	Items                 []NoteItem  `json:"items"`
	Dedup                 DedupReport `json:"dedup"`
	WithdrawnParagraphIDs []string    `json:"withdrawn_paragraph_ids,omitempty"`
	FilePath              string      `json:"file_path,omitempty"`
}

type ConflictCase struct {
	ID             string   `json:"id"`
	ReleaseVersion string   `json:"release_version"`
	Type           string   `json:"type"`
	Severity       string   `json:"severity"`
	Title          string   `json:"title"`
	Subjects       []string `json:"subjects"`
	DedupKey       string   `json:"dedup_key,omitempty"`
	MockStatus     string   `json:"mock_status,omitempty"`
	RecordStatus   string   `json:"record_status,omitempty"`
	OldRelease     string   `json:"old_release,omitempty"`
	ExpectedAction string   `json:"expected_action"`
}

type ConflictMockFile struct {
	Source      string         `json:"source"`
	Description string         `json:"description"`
	Cases       []ConflictCase `json:"cases"`
}

type ConflictView struct {
	ConflictCase
	Status     string `json:"status"`
	Resolution string `json:"resolution"`
}

type ConflictSummary struct {
	Source         string         `json:"source"`
	ReleaseVersion string         `json:"release_version"`
	Total          int            `json:"total"`
	ByType         map[string]int `json:"by_type"`
	ByStatus       map[string]int `json:"by_status"`
	Items          []ConflictView `json:"items"`
}

// APIError is a transport-independent domain error mapped to HTTP status.
type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *APIError) Error() string { return e.Code + ": " + e.Message }

func NewError(code, message string) *APIError { return &APIError{Code: code, Message: message} }

func NotFound(message string) *APIError { return NewError("not_found", message) }
func Conflict(message string) *APIError { return NewError("conflict", message) }
func Invalid(message string) *APIError  { return NewError("invalid_request", message) }
