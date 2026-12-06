package domain

// Influence is the reader-facing attribution returned by the per-sentence
// traceback endpoint.
type Influence struct {
	SegmentIndex int          `json:"segment_index"`
	SentenceID   string       `json:"sentence_id"`
	Text         string       `json:"text"`
	MemoryID     string       `json:"memory_id"`
	SourceID     string       `json:"source_id"`
	Reason       string       `json:"reason"`
	Score        int          `json:"score"`
	Span         Span         `json:"affected_span"`
	MemoryStatus MemoryStatus `json:"memory_status"`
	SourceStatus SourceStatus `json:"source_status"`
	Available    bool         `json:"available"`
}

type BindingView struct {
	Binding Binding `json:"binding"`
	Memory  *Memory `json:"memory,omitempty"`
	Source  *Source `json:"source,omitempty"`
}

type SentenceTrace struct {
	AnswerID      string             `json:"answer_id"`
	Question      string             `json:"question"`
	AnswerStatus  AnswerStatus       `json:"answer_status"`
	Sentence      Sentence           `json:"sentence"`
	Bindings      []BindingView      `json:"bindings"`
	Influences    []Influence        `json:"influences"`
	ReviewEvents  []*ReviewEvent     `json:"review_events"`
	Regenerations []*RegenerationRun `json:"regenerations"`
	Lease         *Lease             `json:"lease,omitempty"`
	Valid         bool               `json:"valid"`
	InvalidReason string             `json:"invalid_reason,omitempty"`
}

type ReviewProgress struct {
	AnswerID         string          `json:"answer_id"`
	Status           AnswerStatus    `json:"status"`
	ProcessingState  ProcessingState `json:"processing_state"`
	NextSentenceID   string          `json:"next_sentence_id,omitempty"`
	NextSegmentIndex int             `json:"next_segment_index,omitempty"`
	Total            int             `json:"total"`
	Confirmed        int             `json:"confirmed"`
	Rejected         int             `json:"rejected"`
	Invalid          int             `json:"invalid"`
	Pending          int             `json:"pending"`
	Complete         bool            `json:"complete"`
}

type RecallHit struct {
	Memory   *Memory  `json:"memory"`
	Source   *Source  `json:"source"`
	Score    int      `json:"score"`
	Keywords []string `json:"matched_keywords"`
	Conflict bool     `json:"conflict"`
}

type RecallExclusion struct {
	MemoryID string `json:"memory_id"`
	SourceID string `json:"source_id"`
	Reason   string `json:"reason"`
}

type RecallResult struct {
	Question  string            `json:"question"`
	Hits      []RecallHit       `json:"hits"`
	Conflicts []Conflict        `json:"conflicts"`
	Excluded  []RecallExclusion `json:"excluded"`
}
