package domain

import "time"

// Annotation lifecycle states.
const (
	StatusPendingReview = "pending_review"
	StatusDisputed      = "disputed"
	StatusApproved      = "approved"
	StatusQuarantined   = "quarantined"
)

// Binding decisions a human arbitrator can make on a disputed image.
const (
	DecisionUphold     = "uphold"
	DecisionCorrect    = "correct"
	DecisionQuarantine = "quarantine"
)

// Event kinds recorded in per-sample history.
const (
	EventIngested     = "ingested"
	EventArbitrated   = "arbitrated"
	EventSensitive    = "sensitive_flagged"
	EventRecategorize = "recategorized"
)

// Sample is one image record in the dataset.
type Sample struct {
	ID                string          `json:"id"`
	Category          string          `json:"category"`
	Source            string          `json:"source"`
	AnnotationVersion string          `json:"annotationVersion"`
	License           string          `json:"license"`
	ContentHash       string          `json:"contentHash"`
	ClusterID         string          `json:"clusterId,omitempty"`
	Status            string          `json:"status"`
	Label             string          `json:"label,omitempty"`
	ModelCandidate    *ModelCandidate `json:"modelCandidate,omitempty"`
	Sensitive         bool            `json:"sensitive"`
	SensitiveReasons  []string        `json:"sensitiveReasons,omitempty"`
	Arbitrations      []Arbitration   `json:"arbitrations,omitempty"`
	History           []HistoryEvent  `json:"history,omitempty"`
	CreatedAt         time.Time       `json:"createdAt"`
	UpdatedAt         time.Time       `json:"updatedAt"`
}

// ModelCandidate is an advisory label produced by a model. It never overrides
// a human annotation on its own.
type ModelCandidate struct {
	Model       string    `json:"model"`
	Label       string    `json:"label"`
	Confidence  float64   `json:"confidence"`
	GeneratedAt time.Time `json:"generatedAt"`
}

// Arbitration records a human decision. Arbitrator is retained permanently.
type Arbitration struct {
	Arbitrator    string    `json:"arbitrator"`
	Decision      string    `json:"decision"`
	Reason        string    `json:"reason"`
	PreviousLabel string    `json:"previousLabel,omitempty"`
	NewLabel      string    `json:"newLabel,omitempty"`
	At            time.Time `json:"at"`
}

// HistoryEvent is an immutable entry in the sample's audit trail.
type HistoryEvent struct {
	Kind   string    `json:"kind"`
	Actor  string    `json:"actor,omitempty"`
	Detail string    `json:"detail,omitempty"`
	At     time.Time `json:"at"`
}

// BBox is a local, mocked bounding box. It is not produced by a live model call.
type BBox struct {
	SampleID string  `json:"sampleId"`
	Label    string  `json:"label"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Width    float64 `json:"width"`
	Height   float64 `json:"height"`
	Score    float64 `json:"score"`
	Source   string  `json:"source"`
}

// CoverageTarget is the expected number of reviewable samples for one slice.
type CoverageTarget struct {
	Category          string `json:"category"`
	Source            string `json:"source"`
	AnnotationVersion string `json:"annotationVersion"`
	Target            int    `json:"target"`
}
