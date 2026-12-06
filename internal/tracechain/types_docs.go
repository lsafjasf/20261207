package tracechain

// ReplayStep is one deterministic arrival-order replay event. Out-of-order
// arrival is preserved because steps are driven by arrivalSeq rather than by
// span start time.
type ReplayStep struct {
	ArrivalSeq       int    `json:"arrivalSeq"`
	ItemID           string `json:"itemId"`
	ItemKind         string `json:"itemKind"`
	SpanID           string `json:"spanId,omitempty"`
	Action           string `json:"action"`
	SpanCountAfter   int    `json:"spanCountAfter"`
	ProcessingStatus string `json:"processingStatus,omitempty"`
	Note             string `json:"note,omitempty"`
}

// ReplayDoc is replay-steps.json.
type ReplayDoc struct {
	Schema     string        `json:"schema"`
	Tool       string        `json:"tool"`
	DatasetID  string        `json:"datasetId"`
	TotalSteps int           `json:"totalSteps"`
	Steps      []*ReplayStep `json:"steps"`
}

// IdentifierObs is one raw->canonical identifier observation for a record
// field. The raw value and the canonical value are both retained so case and
// namespace differences stay auditable.
type IdentifierObs struct {
	TraceID        string `json:"traceId"`
	RecordID       string `json:"recordId"`
	SpanName       string `json:"spanName"`
	Field          string `json:"field"`
	RawValue       string `json:"rawValue"`
	CanonicalValue string `json:"canonicalValue"`
	Changed        bool   `json:"changed"`
	Resolution     string `json:"resolution"`
}

// IdentifierDoc is identifier-diffs.json; Changes is the filtered subset of
// observations whose canonical form differs from the raw value.
type IdentifierDoc struct {
	Schema                      string           `json:"schema"`
	Tool                        string           `json:"tool"`
	DatasetID                   string           `json:"datasetId"`
	TotalIdentifierObservations int              `json:"totalIdentifierObservations"`
	ChangedCount                int              `json:"changedCount"`
	Identifiers                 []*IdentifierObs `json:"identifiers"`
	Changes                     []*IdentifierObs `json:"changes"`
}

// FailureRecord pairs a span identity with one preserved failure record.
type FailureRecord struct {
	TraceID   string  `json:"traceId"`
	SpanID    string  `json:"spanId"`
	RawSpanID string  `json:"rawSpanId"`
	SpanName  string  `json:"spanName"`
	Failure   Failure `json:"failure"`
}

// AnomaliesDoc is anomalies.json: issues plus the raw evidence collections
// (verbatim fragments, failure records, missing spans, uncertainties).
type AnomaliesDoc struct {
	Schema         string           `json:"schema"`
	Tool           string           `json:"tool"`
	DatasetID      string           `json:"datasetId"`
	DatasetVersion string           `json:"datasetVersion"`
	IssueCount     int              `json:"issueCount"`
	Issues         []*Issue         `json:"issues"`
	Fragments      []*RawFragment   `json:"fragments"`
	FailureRecords []*FailureRecord `json:"failureRecords"`
	MissingSpans   []*MissingSpan   `json:"missingSpans"`
	Uncertainties  []*Uncertainty   `json:"uncertainties"`
}

// Report bundles every artefact produced from one dataset run.
type Report struct {
	Dataset       *Dataset
	Replay        *ReplayDoc
	Identifiers   *IdentifierDoc
	Anomalies     *AnomaliesDoc
	Summary       *Summary
	QueryTimeline string
	ReplayOutput  string
}
