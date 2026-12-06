package main

import "time"

// Category is the unified legend classification for a recognized component.
type Category string

const (
	CategoryDoor         Category = "door"
	CategoryWindow       Category = "window"
	CategoryEvacSign     Category = "evacuation_sign"
	CategoryUnclassified Category = "unclassified"
)

// DetectionStatus tracks the review lifecycle of a detected symbol.
type DetectionStatus string

const (
	StatusPending   DetectionStatus = "pending"
	StatusConfirmed DetectionStatus = "confirmed"
	StatusCorrected DetectionStatus = "corrected"
)

// Point is a coordinate on the source drawing screenshot.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Box is an axis-aligned bounding box in original screenshot coordinates.
type Box struct {
	Min Point `json:"min"`
	Max Point `json:"max"`
}

// Features are the graphical traits the recognizer extracted for a symbol.
type Features struct {
	StrokeCount int     `json:"strokeCount"`
	ArcRatio    float64 `json:"arcRatio"`
	AspectRatio float64 `json:"aspectRatio"`
	HasArrow    bool    `json:"hasArrow"`
	Style       string  `json:"style"`
}

// Detection is one recognized component. Coordinates are only meaningful
// for the DrawingVersion they were produced from.
type Detection struct {
	ID             string          `json:"id"`
	DrawingID      string          `json:"drawingId"`
	DrawingVersion int             `json:"drawingVersion"`
	Category       Category        `json:"category"`
	BBox           Box             `json:"bbox"`
	Confidence     float64         `json:"confidence"`
	Features       Features        `json:"features"`
	Status         DetectionStatus `json:"status"`
	BatchID        string          `json:"batchId,omitempty"`
	Stale          bool            `json:"stale"`
}

// Drawing is a floor plan screenshot under review.
type Drawing struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"createdAt"`
}

// BatchItem is the per-item review state inside a confirmation batch.
type BatchItem struct {
	DetectionID string          `json:"detectionId"`
	Status      DetectionStatus `json:"status"`
	ReviewedAt  *time.Time      `json:"reviewedAt,omitempty"`
}

// Batch is a group of detections confirmed or corrected item by item.
type Batch struct {
	ID        string      `json:"id"`
	CreatedAt time.Time   `json:"createdAt"`
	Items     []BatchItem `json:"items"`
	Done      bool        `json:"done"`
}

// LegendSource marks where a legend entry came from.
type LegendSource string

const (
	SourceManual LegendSource = "manual"
	SourceParsed LegendSource = "parsed"
)

// LegendEntry is one row of the unified legend.
type LegendEntry struct {
	Key      string       `json:"key"`
	Category Category     `json:"category"`
	Label    string       `json:"label"`
	Style    string       `json:"style"`
	Source   LegendSource `json:"source"`
	// MergedRows lists source row keys folded into this entry. A merged
	// entry whose rows disagree on category is an anomaly.
	MergedRows []string `json:"mergedRows,omitempty"`
}

// FailureRecord explains why an export run was blocked.
type FailureRecord struct {
	EntryKey string `json:"entryKey"`
	Reason   string `json:"reason"`
}

// ExportRun is one export attempt, numbered sequentially.
type ExportRun struct {
	RunNumber int             `json:"runNumber"`
	StartedAt time.Time       `json:"startedAt"`
	Blocked   bool            `json:"blocked"`
	Failures  []FailureRecord `json:"failures,omitempty"`
}
