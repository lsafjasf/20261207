package adr

import "time"

// BatchItem is one record inside a JSON batch file.
type BatchItem struct {
	DecisionID string `json:"decisionId"`
	Action     string `json:"action"` // conclude | deprecate
	Status     Status `json:"status,omitempty"`
	Conclusion string `json:"conclusion,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// ItemResult records processing state and failure details per item.
type ItemResult struct {
	Index      int       `json:"index"`
	DecisionID string    `json:"decisionId"`
	Action     string    `json:"action"`
	Success    bool      `json:"success"`
	Error      string    `json:"error,omitempty"`
	Version    int       `json:"version,omitempty"`
	At         time.Time `json:"at"`
}

// Batch is a persisted batch of manual conclusions and deprecation reasons.
type Batch struct {
	ID         string       `json:"id"`
	Source     string       `json:"source"`
	Total      int          `json:"total"`
	Succeeded  int          `json:"succeeded"`
	Failed     int          `json:"failed"`
	Status     string       `json:"status"` // processed | partial | failed
	Items      []BatchItem  `json:"items"`
	Results    []ItemResult `json:"results"`
	FailureLog []ItemResult `json:"failureLog,omitempty"`
	CreatedAt  time.Time    `json:"createdAt"`
}

type BatchInput struct {
	Source string      `json:"source"`
	Items  []BatchItem `json:"items"`
}
