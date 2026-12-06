package model

import "time"

type Field struct {
	Path       string   `json:"path"`
	Type       string   `json:"type"`
	Required   bool     `json:"required,omitempty"`
	Enum       []string `json:"enum,omitempty"`
	TargetPath string   `json:"target_path,omitempty"`
	Transform  string   `json:"transform,omitempty"`
}

type Contract struct {
	Name     string                       `json:"name"`
	Fields   []Field                      `json:"fields"`
	EnumMaps map[string]map[string]string `json:"enum_maps,omitempty"`
}

type Contracts struct {
	Source Contract `json:"source"`
	Target Contract `json:"target"`
}

type Observation struct {
	RequestID       string         `json:"request_id"`
	ClientID        string         `json:"client_id"`
	ClientVersion   string         `json:"client_version"`
	ContractVersion string         `json:"contract_version"`
	RequestKind     string         `json:"request_kind,omitempty"`
	CapturedAt      time.Time      `json:"captured_at"`
	Payload         map[string]any `json:"payload"`
}

type Observations struct {
	RunID          string        `json:"run_id"`
	TargetContract string        `json:"target_contract"`
	ForceRequested bool          `json:"force_requested"`
	MinimumSamples int           `json:"minimum_samples"`
	Observations   []Observation `json:"observations"`
}

type Mapping struct {
	ID             string            `json:"id"`
	SourceContract string            `json:"source_contract"`
	TargetContract string            `json:"target_contract"`
	SourcePath     string            `json:"source_path"`
	TargetPath     string            `json:"target_path"`
	Transform      string            `json:"transform"`
	Status         string            `json:"status"`
	Required       bool              `json:"required"`
	Detail         string            `json:"detail"`
	EnumMap        map[string]string `json:"enum_map,omitempty"`
}

type Issue struct {
	Code        string   `json:"code"`
	Severity    string   `json:"severity"`
	Field       string   `json:"field"`
	Value       any      `json:"value"`
	Message     string   `json:"message"`
	Expected    []string `json:"expected,omitempty"`
	Action      string   `json:"action"`
	EvidenceIDs []string `json:"evidence_ids,omitempty"`
}

type Evidence struct {
	ID        string         `json:"id"`
	Kind      string         `json:"kind"`
	Source    string         `json:"source"`
	RunID     string         `json:"run_id,omitempty"`
	RequestID string         `json:"request_id,omitempty"`
	ClientID  string         `json:"client_id,omitempty"`
	At        time.Time      `json:"at"`
	Check     string         `json:"check"`
	Result    string         `json:"result"`
	Detail    string         `json:"detail"`
	Data      map[string]any `json:"data,omitempty"`
}

type Case struct {
	RequestID   string            `json:"request_id"`
	CapturedAt  time.Time         `json:"captured_at"`
	RiskLevel   string            `json:"risk_level"`
	Status      string            `json:"status"`
	Decision    string            `json:"decision"`
	Issues      []Issue           `json:"issues"`
	Evidence    []Evidence        `json:"evidence,omitempty"`
	Normalized  *Normalized       `json:"normalized,omitempty"`
	Quarantined []QuarantineValue `json:"quarantined,omitempty"`
}

type Normalized struct {
	Contract string         `json:"contract"`
	Fields   map[string]any `json:"fields"`
}

type QuarantineValue struct {
	SourcePath string `json:"source_path"`
	Value      any    `json:"value"`
	Reason     string `json:"reason"`
}

type ClientReport struct {
	ClientID        string    `json:"client_id"`
	ClientVersion   string    `json:"client_version"`
	ContractVersion string    `json:"contract_version"`
	RequestKind     string    `json:"request_kind"`
	CapturedAt      time.Time `json:"captured_at"`
	SampleCount     int       `json:"sample_count"`
	RequestIDs      []string  `json:"request_ids"`
	Compatible      bool      `json:"compatible"`
	RiskLevel       string    `json:"risk_level"`
	Status          string    `json:"status"`
	Decision        string    `json:"decision"`
	Reason          string    `json:"reason"`
	Issues          []Issue   `json:"issues"`
	Cases           []Case    `json:"cases"`
}

type MatrixVersion struct {
	Version          string         `json:"version"`
	ContractVersion  string         `json:"contract_version"`
	RequestKind      string         `json:"request_kind"`
	SampleCount      int            `json:"sample_count"`
	CoverageStatus   string         `json:"coverage_status"`
	RiskLevel        string         `json:"risk_level"`
	Status           string         `json:"status"`
	FailureClientIDs []string       `json:"failure_client_ids"`
	IssueCounts      map[string]int `json:"issue_counts"`
	ClientReports    []ClientReport `json:"client_reports"`
	Evidence         []Evidence     `json:"evidence"`
}
