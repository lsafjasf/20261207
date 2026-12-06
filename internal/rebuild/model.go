package rebuild

import "time"

// Message is a single chat message inside a session branch.
type Message struct {
	ID        string    `json:"id"`
	SessionID string    `json:"session_id"`
	BranchID  string    `json:"branch_id"`
	ParentID  string    `json:"parent_id,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	Deleted   bool      `json:"deleted,omitempty"`
}

// Branch is one line of conversation inside a session.
type Branch struct {
	ID         string   `json:"id"`
	SessionID  string   `json:"session_id"`
	MessageIDs []string `json:"message_ids"`
}

// Attachment is a binary object referenced by messages.
type Attachment struct {
	ID       string `json:"id"`
	RefCount int    `json:"ref_count"`
}

// Summary is a per-session summary with a version that must
// match the summary version recorded in the index.
type Summary struct {
	SessionID string `json:"session_id"`
	Version   int    `json:"version"`
}

// Source describes where session data was loaded from, so the
// manifest can attribute every finding back to its origin.
type Source struct {
	Kind string `json:"kind"` // "store" or "mock"
	Name string `json:"name"`
}

// Finding is a single consistency problem discovered while
// building the rebuild manifest.
type Finding struct {
	Kind      string `json:"kind"` // missing_message, missing_branch, dangling_attachment, summary_version_mismatch
	SessionID string `json:"session_id"`
	Ref       string `json:"ref"`
	Detail    string `json:"detail"`
	Source    Source `json:"source"`
}

// AffectedSession aggregates the findings of one session.
type AffectedSession struct {
	SessionID string   `json:"session_id"`
	Findings  []Finding `json:"findings"`
}

// Manifest is the rebuild plan produced before any index write.
type Manifest struct {
	ID               string            `json:"id"`
	CreatedAt        time.Time         `json:"created_at"`
	SessionsTotal    int               `json:"sessions_total"`
	MessagesTotal    int               `json:"messages_total"`
	Findings         []Finding         `json:"findings"`
	AffectedSessions []AffectedSession `json:"affected_sessions"`
}

// HasFindings reports whether the manifest found inconsistencies.
func (m *Manifest) HasFindings() bool { return len(m.Findings) > 0 }
