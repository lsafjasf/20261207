package tracechain

import "encoding/json"

// Span is the canonical, merged view of one trace span. A duplicate delivery
// with the same canonical (trace, span) identity is merged into one Span;
// every source record id and processing status is preserved.
type Span struct {
	TraceID            string            `json:"traceId"`
	RawTraceID         string            `json:"rawTraceId"`
	SpanID             string            `json:"spanId"`
	RawSpanID          string            `json:"rawSpanId"`
	ParentSpanID       string            `json:"parentSpanId,omitempty"`
	RawParentSpanID    string            `json:"rawParentSpanId,omitempty"`
	RetryChainID       string            `json:"retryChainId,omitempty"`
	RawRetryChainID    string            `json:"rawRetryChainId,omitempty"`
	RetryOf            string            `json:"retryOf,omitempty"`
	RawRetryOf         string            `json:"rawRetryOf,omitempty"`
	Attempt            int               `json:"attempt,omitempty"`
	Name               string            `json:"name"`
	Kind               string            `json:"kind"`
	StartTime          string            `json:"startTime"`
	EndTime            string            `json:"endTime"`
	DurationMs         int64             `json:"durationMs"`
	Status             string            `json:"status"`
	Attributes         map[string]string `json:"attributes,omitempty"`
	Failures           []Failure         `json:"failures,omitempty"`
	RecordIDs          []string          `json:"recordIds"`
	ArrivalSeqs        []int             `json:"arrivalSeqs"`
	ProcessingStatuses []string          `json:"processingStatuses"`
	ProcessingStatus   string            `json:"processingStatus"`
	IssueKinds         []string          `json:"issueKinds,omitempty"`

	// parsed bounds used only by the analysis engine (never serialised).
	startClock   int64  `json:"-"`
	endClock     int64  `json:"-"`
	loClock      int64  `json:"-"`
	hiClock      int64  `json:"-"`
	processError string `json:"-"`
}

// TreeNode is one node of the explicit parent tree. Uncertain is set for a
// span whose declared parent target is missing; such a span is rendered as a
// root with an explicit uncertainty note instead of being attached by time.
type TreeNode struct {
	Span       *Span        `json:"span"`
	MissingRef *MissingSpan `json:"missingRef,omitempty"`
	Uncertain  bool         `json:"uncertain"`
	Children   []*TreeNode  `json:"children"`
}

// TraceSummary is one rebuilt trace: time-ordered spans, the explicit tree
// and the concurrency interval ids that belong to it.
type TraceSummary struct {
	TraceID                string      `json:"traceId"`
	RawTraceID             string      `json:"rawTraceId"`
	SpanCount              int         `json:"spanCount"`
	RootSpanIDs            []string    `json:"rootSpanIds"`
	Spans                  []*Span     `json:"spans"`
	Tree                   []*TreeNode `json:"tree"`
	ConcurrencyIntervalIDs []string    `json:"concurrencyIntervalIds"`
}

// Edge is the only kind of causal/call assertion in the report. Edges are
// created solely from explicit parentSpanId / retryOf identifier links.
type Edge struct {
	ID          string `json:"id"`
	TraceID     string `json:"traceId"`
	Kind        string `json:"kind"`
	From        string `json:"from"`
	FromRawID   string `json:"fromRawId"`
	To          string `json:"to"`
	ToRawID     string `json:"toRawId"`
	SourceField string `json:"sourceField"`
	Status      string `json:"status"`
	Uncertain   bool   `json:"uncertain"`
	RecordID    string `json:"recordId"`
	Note        string `json:"note,omitempty"`
}

// ChainMember is one attempt inside a retry chain.
type ChainMember struct {
	SpanID    string    `json:"spanId"`
	RawSpanID string    `json:"rawSpanId"`
	Attempt   int       `json:"attempt"`
	StartTime string    `json:"startTime"`
	EndTime   string    `json:"endTime"`
	Status    string    `json:"status"`
	RecordIDs []string  `json:"recordIds"`
	Failures  []Failure `json:"failures,omitempty"`
}

// MissingAttempt describes a declared retry predecessor that has no span.
type MissingAttempt struct {
	ReferencedRawID    string `json:"referencedRawId"`
	ReferencedSpanID   string `json:"referencedSpanId"`
	ReferencedBySpanID string `json:"referencedBySpanId"`
}

// RetryChain groups attempts by the canonical retryChainId and links them via
// explicit retryOf edges. Broken chains carry the missing attempt evidence.
type RetryChain struct {
	RetryChainID         string           `json:"retryChainId"`
	RawRetryChainID      string           `json:"rawRetryChainId"`
	TraceID              string           `json:"traceId"`
	Members              []ChainMember    `json:"members"`
	ExplicitRetryEdgeIDs []string         `json:"explicitRetryEdgeIds"`
	MissingAttempts      []MissingAttempt `json:"missingAttempts,omitempty"`
	Broken               bool             `json:"broken"`
}

// CIMember is the compact span view embedded in a concurrency interval.
type CIMember struct {
	SpanID    string `json:"spanId"`
	RawSpanID string `json:"rawSpanId"`
	Name      string `json:"name"`
	StartTime string `json:"startTime"`
	EndTime   string `json:"endTime"`
	Status    string `json:"status"`
}

// ConcurrencyInterval is a maximal sweep segment in which at least two spans
// are active. It is an overlap observation, never a call chain.
type ConcurrencyInterval struct {
	ID             string     `json:"id"`
	TraceID        string     `json:"traceId"`
	StartTime      string     `json:"startTime"`
	EndTime        string     `json:"endTime"`
	DurationMs     int64      `json:"durationMs"`
	MaxConcurrency int        `json:"maxConcurrency"`
	ActiveSpanIDs  []string   `json:"activeSpanIds"`
	Members        []CIMember `json:"members"`
}

// OverlapObs records one positive time overlap between two same-trace spans
// together with the explicit relation (if any) that explains the nesting.
type OverlapObs struct {
	TraceID          string `json:"traceId"`
	SpanA            string `json:"spanA"`
	SpanB            string `json:"spanB"`
	RawSpanA         string `json:"rawSpanA"`
	RawSpanB         string `json:"rawSpanB"`
	OverlapStart     string `json:"overlapStart"`
	OverlapEnd       string `json:"overlapEnd"`
	OverlapMs        int64  `json:"overlapMs"`
	ExplicitRelation string `json:"explicitRelation"`
	PairRole         string `json:"pairRole"`
	Causality        string `json:"causality"`
	Note             string `json:"note"`
}

// ProximityObs records a time-adjacent (gap within the configured window)
// pair that does not overlap. inferred is always false: proximity alone must
// never become a call edge.
type ProximityObs struct {
	TraceID          string `json:"traceId"`
	EarlierSpanID    string `json:"earlierSpanId"`
	LaterSpanID      string `json:"laterSpanId"`
	RawEarlierSpanID string `json:"rawEarlierSpanId"`
	RawLaterSpanID   string `json:"rawLaterSpanId"`
	EarlierEndTime   string `json:"earlierEndTime"`
	LaterStartTime   string `json:"laterStartTime"`
	GapMs            int64  `json:"gapMs"`
	ExplicitRelation string `json:"explicitRelation"`
	Causality        string `json:"causality"`
	Inferred         bool   `json:"inferred"`
	Note             string `json:"note"`
}

// CrossTraceObs is a wall-time overlap between spans of different traces. The
// trace context boundary forbids any call inference.
type CrossTraceObs struct {
	TraceA       string `json:"traceA"`
	TraceB       string `json:"traceB"`
	SpanA        string `json:"spanA"`
	SpanB        string `json:"spanB"`
	OverlapStart string `json:"overlapStart"`
	OverlapEnd   string `json:"overlapEnd"`
	OverlapMs    int64  `json:"overlapMs"`
	Note         string `json:"note"`
}

// MissingSpan is a declared identifier target that no span record provides.
type MissingSpan struct {
	TraceID            string `json:"traceId"`
	Field              string `json:"field"`
	Issue              string `json:"issue"`
	ReferencedRawID    string `json:"referencedRawId"`
	ReferencedSpanID   string `json:"referencedSpanId"`
	ReferencedBySpanID string `json:"referencedBySpanId"`
	ReferencedByRawID  string `json:"referencedByRawId"`
	RecordID           string `json:"recordId"`
	Uncertain          bool   `json:"uncertain"`
	Detail             string `json:"detail"`
}

// Uncertainty is a human-facing "we cannot assert this" marker with stable id.
type Uncertainty struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	TraceID    string   `json:"traceId"`
	Subject    string   `json:"subject"`
	Reason     string   `json:"reason"`
	Detail     string   `json:"detail"`
	RelatedIDs []string `json:"relatedIds"`
}

// Issue is one retained anomaly. RawFragment carries the verbatim fragment
// object for malformed fragments.
type Issue struct {
	Kind        string          `json:"kind"`
	TraceID     string          `json:"traceId,omitempty"`
	SpanID      string          `json:"spanId,omitempty"`
	RecordID    string          `json:"recordId,omitempty"`
	Message     string          `json:"message"`
	At          string          `json:"at"`
	RawFragment json.RawMessage `json:"rawFragment,omitempty"`
}

// Counts is the deterministic overview block shared by every report.
type Counts struct {
	Records                int `json:"records"`
	Fragments              int `json:"fragments"`
	Spans                  int `json:"spans"`
	Edges                  int `json:"edges"`
	ResolvedEdges          int `json:"resolvedEdges"`
	UnresolvedEdges        int `json:"unresolvedEdges"`
	RetryChains            int `json:"retryChains"`
	ConcurrencyIntervals   int `json:"concurrencyIntervals"`
	OverlapObservations    int `json:"overlapObservations"`
	ProximityObservations  int `json:"proximityObservations"`
	CrossTraceObservations int `json:"crossTraceObservations"`
	MissingSpans           int `json:"missingSpans"`
	Uncertainties          int `json:"uncertainties"`
	Issues                 int `json:"issues"`
	FailedSpans            int `json:"failedSpans"`
	DuplicateMergedRecords int `json:"duplicateMergedRecords"`
	IdentifierObservations int `json:"identifierObservations"`
	IdentifierChanges      int `json:"identifierChanges"`
}

// Summary is the top-level trace-summary.json document.
type Summary struct {
	Schema                 string                 `json:"schema"`
	Tool                   string                 `json:"tool"`
	Dataset                Meta                   `json:"dataset"`
	Counts                 Counts                 `json:"counts"`
	ProcessingStatusCounts map[string]int         `json:"processingStatusCounts"`
	Traces                 []*TraceSummary        `json:"traces"`
	Edges                  []*Edge                `json:"edges"`
	RetryChains            []*RetryChain          `json:"retryChains"`
	ConcurrencyIntervals   []*ConcurrencyInterval `json:"concurrencyIntervals"`
	OverlapObservations    []*OverlapObs          `json:"overlapObservations"`
	ProximityObservations  []*ProximityObs        `json:"proximityObservations"`
	CrossTraceObservations []*CrossTraceObs       `json:"crossTraceObservations"`
	MissingSpans           []*MissingSpan         `json:"missingSpans"`
	Uncertainties          []*Uncertainty         `json:"uncertainties"`
	Issues                 []*Issue               `json:"issues"`
}
