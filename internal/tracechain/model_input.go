package tracechain

import (
	"encoding/json"
	"os"
)

// Dataset is the local out-of-order mock fixture. It is the single source of
// truth for the rebuild: records arrive with explicit arrivalSeq values that
// deliberately do not match their wall-clock span order.
type Dataset struct {
	Meta      Meta          `json:"meta"`
	Records   []RawRecord   `json:"records"`
	Fragments []RawFragment `json:"fragments"`
}

// Meta carries the dataset version and the analysis window. Version and
// processing status are preserved end-to-end in every output document.
type Meta struct {
	DatasetID         string `json:"datasetId"`
	Version           string `json:"version"`
	Format            int    `json:"format"`
	GeneratedAt       string `json:"generatedAt"`
	Seed              int64  `json:"seed"`
	OutOfOrder        bool   `json:"outOfOrder"`
	ProximityWindowMs int    `json:"proximityWindowMs"`
	Notes             string `json:"notes"`
}

// Failure is one preserved failure record attached to a span attempt.
type Failure struct {
	Code      string `json:"code"`
	Type      string `json:"type"`
	Message   string `json:"message"`
	At        string `json:"at"`
	Attempt   int    `json:"attempt,omitempty"`
	Retryable bool   `json:"retryable"`
}

// RawRecord is one decoded mock record. Optional identifier links use
// omitempty so re-marshalled documents keep the fixture's shape.
type RawRecord struct {
	RecordID         string            `json:"recordId"`
	ArrivalSeq       int               `json:"arrivalSeq"`
	ArrivedAt        string            `json:"arrivedAt"`
	SchemaVersion    string            `json:"schemaVersion"`
	ProcessingStatus string            `json:"processingStatus"`
	ProcessError     string            `json:"processError,omitempty"`
	TraceID          string            `json:"traceId"`
	SpanID           string            `json:"spanId"`
	ParentSpanID     string            `json:"parentSpanId,omitempty"`
	RetryChainID     string            `json:"retryChainId,omitempty"`
	RetryOf          string            `json:"retryOf,omitempty"`
	Attempt          int               `json:"attempt,omitempty"`
	Name             string            `json:"name"`
	Kind             string            `json:"kind"`
	StartTime        string            `json:"startTime"`
	EndTime          string            `json:"endTime"`
	Status           string            `json:"status"`
	Attributes       map[string]string `json:"attributes,omitempty"`
	Failures         []Failure         `json:"failures,omitempty"`
}

// RawFragment is an item that could not be decoded into a RawRecord (bad
// timestamp or missing span id). RawJSON is retained verbatim and archived
// inside anomalies.json instead of being discarded or guessed.
type RawFragment struct {
	FragmentID string          `json:"fragmentId"`
	ArrivalSeq int             `json:"arrivalSeq"`
	TraceID    string          `json:"traceId"`
	Reason     string          `json:"reason"`
	RawJSON    json.RawMessage `json:"rawJson"`
}

// LoadDataset reads and decodes the mock fixture from path.
func LoadDataset(path string) (*Dataset, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var ds Dataset
	if err := json.Unmarshal(data, &ds); err != nil {
		return nil, err
	}
	return &ds, nil
}
