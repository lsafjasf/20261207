package adr

import "time"

const (
	StepPending   = "pending"
	StepRunning   = "running"
	StepSucceeded = "succeeded"
	StepFailed    = "failed"
	StepSkipped   = "skipped"

	OpPending   = "pending"
	OpRunning   = "running"
	OpSucceeded = "succeeded"
	OpFailed    = "failed"
)

// Step is one independently executable segment of an operation.
type Step struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Kind      string            `json:"kind"`
	Payload   map[string]string `json:"payload,omitempty"`
	Status    string            `json:"status"`
	Attempts  int               `json:"attempts"`
	Error     string            `json:"error,omitempty"`
	Output    string            `json:"output,omitempty"`
	UpdatedAt time.Time         `json:"updatedAt,omitempty"`
}

// Operation groups segments for an alternative option of a decision.
type Operation struct {
	ID         string    `json:"id"`
	DecisionID string    `json:"decisionId"`
	OptionID   string    `json:"optionId"`
	OptionName string    `json:"optionName"`
	Status     string    `json:"status"`
	Steps      []Step    `json:"steps"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type StepSpec struct {
	Name    string            `json:"name"`
	Kind    string            `json:"kind"`
	Payload map[string]string `json:"payload,omitempty"`
}

type CreateOperationInput struct {
	DecisionID string     `json:"decisionId"`
	OptionID   string     `json:"optionId"`
	Steps      []StepSpec `json:"steps"`
}

// AlternativeComparison contrasts segmented runs across options.
type AlternativeComparison struct {
	DecisionID string         `json:"decisionId"`
	Options    []OptionReport `json:"options"`
}

type OptionReport struct {
	OptionID    string `json:"optionId"`
	OptionName  string `json:"optionName"`
	OperationID string `json:"operationId"`
	Status      string `json:"status"`
	Total       int    `json:"total"`
	Succeeded   int    `json:"succeeded"`
	Failed      int    `json:"failed"`
	Pending     int    `json:"pending"`
}
