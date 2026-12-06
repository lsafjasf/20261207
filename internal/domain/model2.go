package domain

import (
	"strings"
	"time"
)

// Question is an item that the router must answer using local mock code.
type Question struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	ServiceHint string   `json:"service_hint,omitempty"`
	Language    string   `json:"language,omitempty"`
	Symbol      string   `json:"symbol,omitempty"`
	Keywords    []string `json:"keywords,omitempty"`
}

// EvidenceItem is one routed evidence record attached to a response.
type EvidenceItem struct {
	FragmentID  string `json:"fragment_id"`
	RepoID      string `json:"repo_id"`
	Service     string `json:"service"`
	Language    string `json:"language"`
	Path        string `json:"path"`
	Symbol      string `json:"symbol"`
	Lines       [2]int `json:"lines"`
	Fingerprint string `json:"fingerprint"`
	MatchReason string `json:"match_reason"`
}

// CrossRepoHit is a cross-repository dependency surfaced in a response.
type CrossRepoHit struct {
	ReferenceID     string `json:"reference_id"`
	SourceRepo      string `json:"source_repo"`
	TargetRepo      string `json:"target_repo"`
	TargetSymbol    string `json:"target_symbol"`
	Relation        string `json:"relation"`
	SignatureOK     bool   `json:"signature_ok"`
	TargetAvailable bool   `json:"target_available"`
	Note            string `json:"note,omitempty"`
}

// Gap is an unresolved coverage gap. The router never guesses an
// implementation: missing evidence is recorded here instead.
type Gap struct {
	ID         string     `json:"id"`
	QuestionID string     `json:"question_id,omitempty"`
	Service    string     `json:"service,omitempty"`
	Language   string     `json:"language,omitempty"`
	Symbol     string     `json:"symbol,omitempty"`
	Reason     string     `json:"reason"`
	Status     string     `json:"status"`
	OpenedAt   time.Time  `json:"opened_at"`
	ResolvedAt *time.Time `json:"resolved_at,omitempty"`
	Resolution string     `json:"resolution,omitempty"`
}

// RepoTouches reports whether the gap detail references a repository id.
func (g Gap) RepoTouches(repoID string) bool {
	return strings.Contains(g.Reason, repoID)
}

// QueryRecord is the persisted, item-by-item checkable service response.
type QueryRecord struct {
	ID             string         `json:"id"`
	QuestionID     string         `json:"question_id"`
	Title          string         `json:"title"`
	RequestedAt    time.Time      `json:"requested_at"`
	Service        string         `json:"service"`
	LanguageFilter string         `json:"language_filter,omitempty"`
	Evidence       []EvidenceItem `json:"evidence"`
	CrossRefs      []CrossRepoHit `json:"cross_repo_refs"`
	Gaps           []Gap          `json:"gaps"`
	Coverage       Coverage       `json:"coverage"`
	Stale          bool           `json:"stale"`
	Invalidated    bool           `json:"invalidated,omitempty"`
	InvalidatedAt  *time.Time     `json:"invalidated_at,omitempty"`
	InvalidReason  string         `json:"invalid_reason,omitempty"`
}

// Coverage explains what the response covers, item by item.
type Coverage struct {
	TotalServices   int      `json:"total_services"`
	MatchedServices []string `json:"matched_services"`
	LanguagesAsked  []string `json:"languages_asked,omitempty"`
	LanguagesFound  []string `json:"languages_found"`
	EvidenceCount   int      `json:"evidence_count"`
	CrossRepoCount  int      `json:"cross_repo_count"`
	GapCount        int      `json:"gap_count"`
	FullyCovered    bool     `json:"fully_covered"`
	Summary         string   `json:"summary"`
}

// PermissionEvent is an append-only audit entry for permission changes.
type PermissionEvent struct {
	ID       string    `json:"id"`
	RepoID   string    `json:"repo_id"`
	Action   string    `json:"action"`
	Reason   string    `json:"reason,omitempty"`
	At       time.Time `json:"at"`
	Sequence int       `json:"sequence"`
}
