package main

import "time"

// SchemaVersion is bumped whenever the on-disk state layout changes.
const SchemaVersion = 1

// Conflict item keys: the four chart dimensions that must match the query.
const (
	ItemTitle      = "title"
	ItemUnit       = "unit"
	ItemLegend     = "legend"
	ItemTimeWindow = "timeWindow"
)

// Conflict kinds.
const (
	KindMismatch         = "mismatch"          // candidate value differs from locked snapshot
	KindMissingLegend    = "missing_legend"    // snapshot series has no candidate legend entry
	KindFabricatedLegend = "fabricated_legend" // candidate legend has no backing snapshot series
)

// Conflict lifecycle statuses.
const (
	StatusOpen        = "open"
	StatusConfirmed   = "confirmed"
	StatusDisputed    = "disputed"
	StatusInvalidated = "invalidated" // data refresh changed the underlying item
	StatusResolved    = "resolved"    // no longer present after re-check
	StatusSuperseded  = "superseded"  // replaced by a newer candidate version
)

// Candidate lifecycle statuses.
const (
	CandidateDraft      = "draft"
	CandidateConflicted = "conflicted"
	CandidateValidated  = "validated"
	CandidateDelivered  = "delivered"
	CandidateStale      = "stale"      // snapshot changed after validation; must re-validate
	CandidateSuperseded = "superseded" // newer candidate version exists
)

// TimeWindow is the exact query time range the chart is allowed to show.
type TimeWindow struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// FieldSpec is the locked field-level semantics ("字段口径") of a query.
type FieldSpec struct {
	Field    string `json:"field"`
	Label    string `json:"label"`
	Unit     string `json:"unit"`
	Agg      string `json:"agg"`
	DataType string `json:"dataType"`
}

// Series is one legend-bearing data slice inside a query result.
type Series struct {
	Key    string        `json:"key"`
	Label  string        `json:"label"`
	Unit   string        `json:"unit"`
	Points []SeriesPoint `json:"points"`
}

// SeriesPoint is a single timestamped observation.
type SeriesPoint struct {
	At    time.Time `json:"at"`
	Value float64   `json:"value"`
}

// QueryPayload is the raw query result the chart must be faithful to.
type QueryPayload struct {
	Title      string      `json:"title"`
	Unit       string      `json:"unit"`
	TimeWindow TimeWindow  `json:"timeWindow"`
	Fields     []FieldSpec `json:"fields"`
	Series     []Series    `json:"series"`
}

// LegendEntry is one candidate legend item.
type LegendEntry struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// ChartConfig is the AI-generated chart description under review.
type ChartConfig struct {
	Title      string        `json:"title"`
	Unit       string        `json:"unit"`
	Legend     []LegendEntry `json:"legend"`
	TimeWindow TimeWindow    `json:"timeWindow"`
}

// ManualConfirmation records a human decision on a specific conflict item.
type ManualConfirmation struct {
	Caller     string    `json:"caller"`
	Decision   string    `json:"decision"` // confirmed | disputed
	Note       string    `json:"note,omitempty"`
	SnapshotID string    `json:"snapshotId"`
	At         time.Time `json:"at"`
}

// Conflict is one per-item mismatch between a candidate and its locked snapshot.
type Conflict struct {
	ID          string               `json:"id"`
	SnapshotID  string               `json:"snapshotId"`
	CandidateID string               `json:"candidateId"`
	Version     int                  `json:"version"`
	Item        string               `json:"item"`
	Kind        string               `json:"kind"`
	Expected    any                  `json:"expected"`
	Actual      any                  `json:"actual"`
	Status      string               `json:"status"`
	Blocking    bool                 `json:"blocking"`
	Confirmable bool                 `json:"confirmable"`
	Manual      *ManualConfirmation  `json:"manual,omitempty"`
	History     []ManualConfirmation `json:"history,omitempty"`
	CreatedAt   time.Time            `json:"createdAt"`
	UpdatedAt   time.Time            `json:"updatedAt"`
}

// ChartCandidate is a versioned AI chart draft tied to one query snapshot.
type ChartCandidate struct {
	ID          string      `json:"id"`
	QueryID     string      `json:"queryId"`
	SnapshotID  string      `json:"snapshotId"`
	Version     int         `json:"version"`
	Source      string      `json:"source"` // manual | mock-replay
	Config      ChartConfig `json:"config"`
	Status      string      `json:"status"`
	ConflictIDs []string    `json:"conflictIds"`
	ValidatedAt *time.Time  `json:"validatedAt,omitempty"`
	Delivery    *Delivery   `json:"delivery,omitempty"`
	CreatedAt   time.Time   `json:"createdAt"`
	UpdatedAt   time.Time   `json:"updatedAt"`
}

// Delivery is the evidence record of a chart written to a JSON file.
type Delivery struct {
	Path        string    `json:"path"`
	Caller      string    `json:"caller"`
	Version     int       `json:"version"`
	SnapshotID  string    `json:"snapshotId"`
	DeliveredAt time.Time `json:"deliveredAt"`
}

// ReplayRun keeps full history of a local mock replay.
type ReplayRun struct {
	ID           string    `json:"id"`
	Scenario     string    `json:"scenario"`
	SnapshotIDs  []string  `json:"snapshotIds"`
	CandidateIDs []string  `json:"candidateIds"`
	ConflictIDs  []string  `json:"conflictIds"`
	ReplayedAt   time.Time `json:"replayedAt"`
}
