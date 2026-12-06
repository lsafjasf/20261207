package models

import "time"

// Status is the review lifecycle shared by nodes and edges.
type Status string

const (
	StatusPending   Status = "pending"
	StatusConfirmed Status = "confirmed"
	StatusRejected  Status = "rejected"
)

// Point is a position on the editable canvas.
type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// BBox is an axis-aligned region in source-photo pixel coordinates.
type BBox struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// TextRegion records where the extractor saw a label on the photo.
type TextRegion struct {
	Label string `json:"label"`
	BBox  BBox   `json:"bbox"`
	Score int    `json:"score"`
}

// PositionChange keeps the original and current position for the audit trail.
type PositionChange struct {
	From    Point     `json:"from"`
	To      Point     `json:"to"`
	Changed time.Time `json:"changed"`
	By      string    `json:"by"`
}

// Observation is one extractor sighting of the same node across runs.
type Observation struct {
	RunID       string       `json:"runId"`
	Version     string       `json:"version"`
	BBox        BBox         `json:"bbox"`
	Center      Point        `json:"center"`
	TextRegions []TextRegion `json:"textRegions,omitempty"`
	At          time.Time    `json:"at"`
}

// Node is an editable graph vertex.
type Node struct {
	ID           string           `json:"id"`
	SourceRef    string           `json:"sourceRef"`
	Label        string           `json:"label"`
	Candidates   []string         `json:"candidates,omitempty"`
	Status       Status           `json:"status"`
	Original     Point            `json:"original"`
	Position     Point            `json:"position"`
	Size         Point            `json:"size"`
	SourceBBox   *BBox            `json:"sourceBBox,omitempty"`
	Observations []Observation    `json:"observations,omitempty"`
	FirstSeenRun string           `json:"firstSeenRun"`
	LastSeenRun  string           `json:"lastSeenRun"`
	ConfirmedBy  string           `json:"confirmedBy,omitempty"`
	ConfirmedAt  *time.Time       `json:"confirmedAt,omitempty"`
	Changes      []PositionChange `json:"changes,omitempty"`
	Stale        bool             `json:"stale,omitempty"`
}

// EdgeEndpoint references one side of a connection.
type EdgeEndpoint struct {
	NodeID     string `json:"nodeId"`
	AnchorBBox *BBox  `json:"anchorBBox,omitempty"`
}

// DiffRange is the subset of a run that an undeterminable edge belongs to,
// kept so reviewers can reproduce what the extractor saw.
type DiffRange struct {
	RunID       string   `json:"runId"`
	Version     string   `json:"version"`
	Index       int      `json:"index"`
	TotalInRun  int      `json:"totalInRun"`
	Changed     []string `json:"changed,omitempty"`
	Description string   `json:"description"`
}

// Edge is a directed connection from -> to.
type Edge struct {
	ID                 string       `json:"id"`
	SourceRef          string       `json:"sourceRef"`
	From               EdgeEndpoint `json:"from"`
	To                 EdgeEndpoint `json:"to"`
	Label              string       `json:"label,omitempty"`
	Status             Status       `json:"status"`
	Undeterminable     bool         `json:"undeterminable"`
	DirectionConfident bool         `json:"directionConfident"`
	FirstSeenRun       string       `json:"firstSeenRun"`
	LastSeenRun        string       `json:"lastSeenRun"`
	Diff               *DiffRange   `json:"diff,omitempty"`
	ConfirmedBy        string       `json:"confirmedBy,omitempty"`
	ConfirmedAt        *time.Time   `json:"confirmedAt,omitempty"`
	Stale              bool         `json:"stale,omitempty"`
}

// Warning flags graph-level problems that must be shown explicitly.
type Warning struct {
	Code     string   `json:"code"`
	Severity string   `json:"severity"`
	Message  string   `json:"message"`
	NodeIDs  []string `json:"nodeIds,omitempty"`
	EdgeIDs  []string `json:"edgeIds,omitempty"`
}

// AuditEntry records every human or system mutation for the JSON ledger.
type AuditEntry struct {
	At     time.Time   `json:"at"`
	Actor  string      `json:"actor"`
	Role   string      `json:"role"`
	Action string      `json:"action"`
	Target string      `json:"target"`
	RunID  string      `json:"runId,omitempty"`
	Before interface{} `json:"before,omitempty"`
	After  interface{} `json:"after,omitempty"`
	Note   string      `json:"note,omitempty"`
}

// Run is one extraction pass over one photo.
type Run struct {
	ID          string    `json:"id"`
	Number      int       `json:"number"`
	Version     string    `json:"version"`
	ImageName   string    `json:"imageName"`
	ImageSHA256 string    `json:"imageSha256"`
	ImageBytes  int64     `json:"imageBytes"`
	At          time.Time `json:"at"`
	TriggeredBy string    `json:"triggeredBy"`
	Status      string    `json:"status"`
	Added       []string  `json:"added"`
	Updated     []string  `json:"updated"`
	Preserved   []string  `json:"preserved"`
	Warnings    []Warning `json:"warnings,omitempty"`
}

// Board is the aggregate persisted as one JSON document.
type Board struct {
	ID         string       `json:"id"`
	Name       string       `json:"name"`
	CreatedAt  time.Time    `json:"createdAt"`
	UpdatedAt  time.Time    `json:"updatedAt"`
	RunCounter int          `json:"runCounter"`
	Runs       []Run        `json:"runs"`
	Nodes      []*Node      `json:"nodes"`
	Edges      []*Edge      `json:"edges"`
	Warnings   []Warning    `json:"warnings"`
	Audit      []AuditEntry `json:"audit"`
}
