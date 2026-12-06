// Package domain defines the preference-explainability core entities and the
// JSON response shapes shared by the HTTP API, the demo scenario and the
// snapshot files.
package domain

import "time"

// PreferenceStatus is the lifecycle state of a preference/memory row.
type PreferenceStatus string

const (
	StatusActive   PreferenceStatus = "active"
	StatusDisabled PreferenceStatus = "disabled"
	StatusDeleted  PreferenceStatus = "deleted"
)

// ReasonStatus tracks the synchronous invalidation of explanation reasons.
type ReasonStatus string

const (
	ReasonActive      ReasonStatus = "active"
	ReasonInvalidated ReasonStatus = "invalidated"
)

// Factor types emitted by the local mock rule ranker.
const (
	FactorTagMatch         = "preference_tag_match"
	FactorSensitiveApplied = "sensitive_preference_applied"
)

// Anomaly tags preserved on interface responses.
const (
	AnomalyRankJump   = "rank_jump"
	AnomalyScoreBoost = "score_boost"
)

// Preference is a tenant-scoped personalization memory row. SensitiveText is
// never serialized: sensitive memories only ever reach responses as redacted
// factor metadata.
type Preference struct {
	ID            string           `json:"id"`
	TenantID      string           `json:"tenant_id"`
	Kind          string           `json:"kind"`
	Tag           string           `json:"tag,omitempty"`
	Label         string           `json:"label"`
	Version       int              `json:"version"`
	Status        PreferenceStatus `json:"status"`
	Sensitive     bool             `json:"sensitive"`
	SensitiveText string           `json:"-"`
}

// Candidate is a mock-ranked item in the local catalog.
type Candidate struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	BaseScore float64  `json:"base_score"`
	Tags      []string `json:"tags"`
}

// Rule is a mock contribution rule linking a preference to a candidate.
type Rule struct {
	PreferenceID string  `json:"preference_id"`
	CandidateID  string  `json:"candidate_id"`
	FactorType   string  `json:"factor_type"`
	Contrib      float64 `json:"contrib"`
	Uplift       int     `json:"uplift"`
}

// Factor is one explainable contribution attached to a ranked candidate.
type Factor struct {
	PreferenceID      string  `json:"preference_id"`
	PreferenceVersion int     `json:"preference_version"`
	FactorType        string  `json:"factor_type"`
	Contrib           float64 `json:"contrib"`
	Uplift            int     `json:"uplift"`
	Redacted          bool    `json:"redacted"`
}

// RankedItem is one candidate in a personalized result.
type RankedItem struct {
	Rank         int       `json:"rank"`
	Candidate    Candidate `json:"candidate"`
	Score        float64   `json:"score"`
	BaseScore    float64   `json:"base_score"`
	BaselineRank int       `json:"baseline_rank"`
	// Delta is baseline_rank - rank: positive means the candidate moved up.
	Delta        int      `json:"delta"`
	AnomalyTags  []string `json:"anomaly_tags"`
	Anomaly      bool     `json:"anomaly"`
	Explanations []Factor `json:"explanations"`
}

// AnomalyItem is the compact anomaly entry used in the summary.
type AnomalyItem struct {
	Rank        int      `json:"rank"`
	CandidateID string   `json:"candidate_id"`
	Tags        []string `json:"tags"`
}

// AnomalySummary lists the anomaly items retained in the response.
type AnomalySummary struct {
	Count int           `json:"count"`
	Items []AnomalyItem `json:"items"`
}

// Result is the full personalized ranking response with explainable factors.
type Result struct {
	RunID          string         `json:"run_id"`
	Engine         string         `json:"engine"`
	TenantID       string         `json:"tenant_id"`
	MemoryRevision int            `json:"memory_revision"`
	MemoryVersions map[string]int `json:"memory_versions"`
	GeneratedAt    time.Time      `json:"generated_at"`
	Items          []RankedItem   `json:"items"`
	Anomalies      AnomalySummary `json:"anomalies"`
}

// Revision is one append-only memory-version trajectory entry.
type Revision struct {
	Revision     int            `json:"revision"`
	At           time.Time      `json:"at"`
	Action       string         `json:"action"`
	PreferenceID string         `json:"preference_id,omitempty"`
	Versions     map[string]int `json:"versions"`
}

// Reason is an explainability reason linking a preference to a candidate.
type Reason struct {
	ID               string       `json:"id"`
	TenantID         string       `json:"tenant_id"`
	PreferenceID     string       `json:"preference_id"`
	CandidateID      string       `json:"candidate_id"`
	FactorType       string       `json:"factor_type"`
	Status           ReasonStatus `json:"status"`
	CreatedAt        time.Time    `json:"created_at"`
	InvalidatedAt    *time.Time   `json:"invalidated_at,omitempty"`
	InvalidateReason string       `json:"invalidate_reason,omitempty"`
}

// DiffEntry describes one candidate's rank movement between two results.
type DiffEntry struct {
	CandidateID string   `json:"candidate_id"`
	BeforeRank  int      `json:"before_rank"`
	AfterRank   int      `json:"after_rank"`
	Delta       int      `json:"delta"` // before_rank - after_rank (positive = improved)
	Attribution []string `json:"attribution"`
}

// ActionReport is returned by disable/delete operations and feeds snapshots.
type ActionReport struct {
	TenantID           string      `json:"tenant_id"`
	Action             string      `json:"action"`
	PreferenceID       string      `json:"preference_id"`
	PreferenceVersion  int         `json:"preference_version"`
	MemoryRevision     int         `json:"memory_revision"`
	SnapshotPath       string      `json:"snapshot_path"`
	SnapshotHash       string      `json:"snapshot_hash"`
	Before             *Result     `json:"before,omitempty"`
	After              *Result     `json:"after"`
	Diff               []DiffEntry `json:"diff"`
	ChangedCount       int         `json:"changed_count"`
	InvalidatedReasons []Reason    `json:"invalidated_reasons,omitempty"`
	RevisionTrail      []Revision  `json:"revision_trail"`
}

// SnapshotEnvelope is the on-disk JSON snapshot document.
type SnapshotEnvelope struct {
	Schema             string         `json:"snapshot_schema"`
	SnapshotID         string         `json:"snapshot_id"`
	TenantID           string         `json:"tenant_id"`
	CreatedAt          time.Time      `json:"created_at"`
	ScenarioRunID      string         `json:"scenario_run_id,omitempty"`
	Event              string         `json:"event"`
	Action             string         `json:"action"`
	PreferenceID       string         `json:"preference_id"`
	PreferenceVersion  int            `json:"preference_version"`
	MemoryRevision     int            `json:"memory_revision"`
	MemoryVersions     map[string]int `json:"memory_versions"`
	Result             *Result        `json:"result"`
	Diff               []DiffEntry    `json:"diff,omitempty"`
	InvalidatedReasons []Reason       `json:"invalidated_reasons,omitempty"`
}

// APIError is the standard JSON error body.
type APIError struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *APIError) Error() string { return e.Code + ": " + e.Message }

// NewAPIError builds an APIError.
func NewAPIError(status int, code, message string) *APIError {
	return &APIError{Status: status, Code: code, Message: message}
}
