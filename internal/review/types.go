package review

import "time"

const SchemaVersion = "reviewdedupe/v1"

const (
	StatusOpen     = "open"
	StatusResolved = "resolved"
	StatusReopened = "reopened"
)

const (
	AnchorActive   = "active"
	AnchorStale    = "stale"
	AnchorArchived = "archived"
)

type Turn struct {
	ID          string            `json:"id"`
	ExecutionID string            `json:"execution_id,omitempty"`
	Version     string            `json:"version,omitempty"`
	Role        string            `json:"role"`
	Author      string            `json:"author,omitempty"`
	At          time.Time         `json:"at"`
	Kind        string            `json:"kind,omitempty"`
	Content     string            `json:"content"`
	CommentIDs  []string          `json:"comment_ids,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

type Evidence struct {
	Kind   string `json:"kind"`
	Source string `json:"source,omitempty"`
	Detail string `json:"detail"`
	SHA256 string `json:"sha256,omitempty"`
}

type SourceRef struct {
	Kind         string    `json:"kind"`
	SubmissionID string    `json:"submission_id,omitempty"`
	Round        int       `json:"round,omitempty"`
	RevisionID   string    `json:"revision_id,omitempty"`
	CommitSHA    string    `json:"commit_sha,omitempty"`
	Repo         string    `json:"repo,omitempty"`
	Path         string    `json:"path,omitempty"`
	Line         int       `json:"line,omitempty"`
	Reviewer     string    `json:"reviewer,omitempty"`
	ReceivedAt   time.Time `json:"received_at"`
	URL          string    `json:"url,omitempty"`
}

type LeaseRef struct {
	ID         string    `json:"id"`
	Resource   string    `json:"resource"`
	Owner      string    `json:"owner"`
	Fence      int64     `json:"fence"`
	AcquiredAt time.Time `json:"acquired_at"`
	ExpiresAt  time.Time `json:"expires_at"`
}

type Lease struct {
	LeaseRef
	Token      string     `json:"token"`
	Status     string     `json:"status"`
	ReleasedAt *time.Time `json:"released_at,omitempty"`
}

type LeaseRequest struct {
	ID         string `json:"id,omitempty"`
	Resource   string `json:"resource"`
	Owner      string `json:"owner"`
	TTLSeconds int    `json:"ttl_seconds"`
	Token      string `json:"token,omitempty"`
}

type Anchor struct {
	Path       string    `json:"path"`
	Line       int       `json:"line"`
	EndLine    int       `json:"end_line,omitempty"`
	RevisionID string    `json:"revision_id"`
	CommitSHA  string    `json:"commit_sha"`
	Valid      bool      `json:"valid"`
	Context    string    `json:"context,omitempty"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type AnchorMapping struct {
	FromRevision string  `json:"from_revision"`
	ToRevision   string  `json:"to_revision"`
	OldPath      string  `json:"old_path"`
	NewPath      string  `json:"new_path"`
	OldLine      int     `json:"old_line"`
	NewLine      int     `json:"new_line"`
	Reason       string  `json:"reason"`
	Confidence   float64 `json:"confidence"`
	Changed      bool    `json:"changed,omitempty"`
}

type AnchorHistory struct {
	ID               string         `json:"id"`
	Path             string         `json:"path"`
	Line             int            `json:"line"`
	EndLine          int            `json:"end_line,omitempty"`
	RevisionID       string         `json:"revision_id"`
	CommitSHA        string         `json:"commit_sha"`
	Reason           string         `json:"reason"`
	Valid            bool           `json:"valid"`
	ArchivedAt       time.Time      `json:"archived_at"`
	Source           SourceRef      `json:"source"`
	ProcessingStatus string         `json:"processing_status"`
	Lease            *LeaseRef      `json:"lease,omitempty"`
	Mapping          *AnchorMapping `json:"mapping,omitempty"`
	Note             string         `json:"note,omitempty"`
}

type ActionRecord struct {
	ID                   string      `json:"id"`
	Fingerprint          string      `json:"fingerprint"`
	Type                 string      `json:"type"`
	Actor                string      `json:"actor"`
	At                   time.Time   `json:"at"`
	Assignee             string      `json:"assignee,omitempty"`
	Note                 string      `json:"note,omitempty"`
	DuplicateOccurrences int         `json:"duplicate_occurrences,omitempty"`
	Sources              []SourceRef `json:"sources,omitempty"`
}

type Comment struct {
	ID                string          `json:"id"`
	ExternalID        string          `json:"external_id,omitempty"`
	Repo              string          `json:"repo"`
	DedupeKey         string          `json:"dedupe_key"`
	OriginalDedupeKey string          `json:"original_dedupe_key"`
	Path              string          `json:"path"`
	Line              int             `json:"line"`
	EndLine           int             `json:"end_line,omitempty"`
	IssueType         string          `json:"issue_type"`
	SuggestedVersion  string          `json:"suggested_version"`
	Title             string          `json:"title"`
	Body              string          `json:"body"`
	Severity          string          `json:"severity,omitempty"`
	Status            string          `json:"status"`
	Assignee          string          `json:"assignee,omitempty"`
	Occurrences       int             `json:"occurrences"`
	Sources           []SourceRef     `json:"sources"`
	Conversation      []Turn          `json:"conversation"`
	Anchor            *Anchor         `json:"anchor,omitempty"`
	AnchorHistory     []AnchorHistory `json:"anchor_history"`
	Actions           []ActionRecord  `json:"actions"`
	Lease             *LeaseRef       `json:"lease,omitempty"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
	LastSeenAt        time.Time       `json:"last_seen_at"`
}

type Rename struct {
	OldPath string `json:"old_path"`
	NewPath string `json:"new_path"`
}

type FileSnapshot struct {
	Path      string   `json:"path"`
	SHA256    string   `json:"sha256,omitempty"`
	LineCount int      `json:"line_count"`
	Lines     []string `json:"lines,omitempty"`
}

type Revision struct {
	ID        string                  `json:"id"`
	Repo      string                  `json:"repo,omitempty"`
	Order     int                     `json:"order,omitempty"`
	CommitSHA string                  `json:"commit_sha"`
	ParentSHA string                  `json:"parent_sha,omitempty"`
	Kind      string                  `json:"kind"`
	CreatedAt time.Time               `json:"created_at"`
	Message   string                  `json:"message,omitempty"`
	ForcePush bool                    `json:"force_push,omitempty"`
	Renames   []Rename                `json:"renames,omitempty"`
	Mappings  []AnchorMapping         `json:"mappings,omitempty"`
	Files     map[string]FileSnapshot `json:"files,omitempty"`
}

type IncomingComment struct {
	ID               string     `json:"id,omitempty"`
	Path             string     `json:"path"`
	Line             int        `json:"line"`
	EndLine          int        `json:"end_line,omitempty"`
	IssueType        string     `json:"issue_type"`
	SuggestedVersion string     `json:"suggested_version"`
	Title            string     `json:"title"`
	Body             string     `json:"body"`
	Severity         string     `json:"severity,omitempty"`
	Reviewer         string     `json:"reviewer,omitempty"`
	ContextLine      string     `json:"context_line,omitempty"`
	Actions          []Action   `json:"actions,omitempty"`
	Source           *SourceRef `json:"source,omitempty"`
}

type Action struct {
	ID               string    `json:"id"`
	Type             string    `json:"type"`
	CommentID        string    `json:"comment_id,omitempty"`
	ExternalID       string    `json:"external_id,omitempty"`
	DedupeKey        string    `json:"dedupe_key,omitempty"`
	Repo             string    `json:"repo,omitempty"`
	Path             string    `json:"path,omitempty"`
	Line             int       `json:"line,omitempty"`
	IssueType        string    `json:"issue_type,omitempty"`
	SuggestedVersion string    `json:"suggested_version,omitempty"`
	Actor            string    `json:"actor"`
	At               time.Time `json:"at,omitempty"`
	Assignee         string    `json:"assignee,omitempty"`
	Note             string    `json:"note,omitempty"`
}

type Submission struct {
	ID              string            `json:"id"`
	Repo            string            `json:"repo"`
	Round           int               `json:"round"`
	SubmittedAt     time.Time         `json:"submitted_at"`
	Executor        string            `json:"executor,omitempty"`
	AnalyzerVersion string            `json:"analyzer_version,omitempty"`
	ResultVersion   string            `json:"result_version,omitempty"`
	LeaseID         string            `json:"lease_id,omitempty"`
	Revision        Revision          `json:"revision"`
	Turns           []Turn            `json:"turns,omitempty"`
	Evidence        []Evidence        `json:"evidence,omitempty"`
	Comments        []IncomingComment `json:"comments"`
	Actions         []Action          `json:"actions,omitempty"`
}

type ExecutionResult struct {
	ID                   string     `json:"id"`
	SubmissionID         string     `json:"submission_id"`
	Repo                 string     `json:"repo"`
	Round                int        `json:"round"`
	Version              string     `json:"version"`
	AnalyzerVersion      string     `json:"analyzer_version,omitempty"`
	ResultVersion        string     `json:"result_version,omitempty"`
	RevisionID           string     `json:"revision_id"`
	CommitSHA            string     `json:"commit_sha"`
	Status               string     `json:"status"`
	StartedAt            time.Time  `json:"started_at"`
	FinishedAt           time.Time  `json:"finished_at"`
	Evidence             []Evidence `json:"evidence,omitempty"`
	Turns                []Turn     `json:"turns"`
	AffectedCommentIDs   []string   `json:"affected_comment_ids"`
	ReceivedCount        int        `json:"received_count"`
	CreatedCount         int        `json:"created_count"`
	MergedCount          int        `json:"merged_count"`
	MigratedCount        int        `json:"migrated_count"`
	StaleCount           int        `json:"stale_count"`
	DuplicateActionCount int        `json:"duplicate_action_count"`
}

type StaleReference struct {
	CommentID    string    `json:"comment_id,omitempty"`
	DedupeKey    string    `json:"dedupe_key"`
	Repo         string    `json:"repo"`
	Path         string    `json:"path"`
	Line         int       `json:"line"`
	Reason       string    `json:"reason"`
	SubmissionID string    `json:"submission_id"`
	At           time.Time `json:"at"`
	Note         string    `json:"note,omitempty"`
}

type Stats struct {
	Comments             int `json:"comments"`
	Open                 int `json:"open"`
	Resolved             int `json:"resolved"`
	Reopened             int `json:"reopened"`
	MergedOccurrences    int `json:"merged_occurrences"`
	AnchorHistoryRecords int `json:"anchor_history_records"`
	Executions           int `json:"executions"`
	ActiveLeases         int `json:"active_leases"`
	StaleReferences      int `json:"stale_references"`
}

type Snapshot struct {
	SchemaVersion   string            `json:"schema_version"`
	GeneratedAt     time.Time         `json:"generated_at"`
	FenceCounter    int64             `json:"fence_counter"`
	Comments        []*Comment        `json:"comments"`
	Executions      []ExecutionResult `json:"executions"`
	Revisions       []Revision        `json:"revisions"`
	Leases          []Lease           `json:"leases"`
	SubmissionIDs   []string          `json:"submission_ids"`
	StaleReferences []StaleReference  `json:"stale_references"`
	Stats           Stats             `json:"stats"`
}

type ApplyReport struct {
	SubmissionID       string           `json:"submission_id"`
	ExecutionID        string           `json:"execution_id"`
	Version            string           `json:"version"`
	Repo               string           `json:"repo"`
	Received           int              `json:"received"`
	Created            int              `json:"created"`
	Merged             int              `json:"merged"`
	Migrated           int              `json:"migrated"`
	Stale              int              `json:"stale"`
	DuplicateActions   int              `json:"duplicate_actions"`
	AffectedCommentIDs []string         `json:"affected_comment_ids"`
	Comments           []*Comment       `json:"comments"`
	Execution          ExecutionResult  `json:"execution"`
	StaleReferences    []StaleReference `json:"stale_references,omitempty"`
}

type CommentFilter struct {
	Repo      string
	Status    string
	IssueType string
	Assignee  string
	Stale     bool
}
