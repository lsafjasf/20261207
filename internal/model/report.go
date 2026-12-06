package model

import "time"

type Summary struct {
	ClientCount             int `json:"client_count"`
	ObservationCount        int `json:"observation_count"`
	MappingCount            int `json:"mapping_count"`
	UnknownEnumCount        int `json:"unknown_enum_count"`
	FailureClientCount      int `json:"failure_client_count"`
	InsufficientClientCount int `json:"insufficient_client_count"`
	HighRiskVersionCount    int `json:"high_risk_version_count"`
}

type BlockingClient struct {
	ClientID         string `json:"client_id"`
	ClientVersion    string `json:"client_version"`
	ContractVersion  string `json:"contract_version"`
	SampleCount      int    `json:"sample_count"`
	MinimumSamples   int    `json:"minimum_samples"`
	UnknownEnumCount int    `json:"unknown_enum_count"`
	Ready            bool   `json:"ready"`
	Reason           string `json:"reason"`
}

type SufficientClient struct {
	ClientID         string `json:"client_id"`
	ClientVersion    string `json:"client_version"`
	ContractVersion  string `json:"contract_version"`
	SampleCount      int    `json:"sample_count"`
	MinimumSamples   int    `json:"minimum_samples"`
	UnknownEnumCount int    `json:"unknown_enum_count"`
	Ready            bool   `json:"ready"`
	Reason           string `json:"reason"`
}

type Gate struct {
	TargetContract    string             `json:"target_contract"`
	ForceRequested    bool               `json:"force_requested"`
	MinimumSamples    int                `json:"minimum_samples"`
	Decision          string             `json:"decision"`
	RiskLevel         string             `json:"risk_level"`
	Reason            string             `json:"reason"`
	BlockingClients   []BlockingClient   `json:"blocking_clients"`
	SufficientClients []SufficientClient `json:"sufficient_clients"`
	Evidence          []Evidence         `json:"evidence"`
	RecordedAt        time.Time          `json:"recorded_at"`
	SnapshotID        string             `json:"snapshot_id,omitempty"`
	RollbackPointID   string             `json:"rollback_point_id,omitempty"`
}

type Report struct {
	FormatVersion  string          `json:"format_version"`
	GeneratedAt    time.Time       `json:"generated_at"`
	ServiceVersion string          `json:"service_version"`
	GoVersion      string          `json:"go_version"`
	SchemaVersion  string          `json:"schema_version"`
	MappingVersion string          `json:"mapping_version"`
	RunID          string          `json:"run_id"`
	Matrix         []MatrixVersion `json:"matrix"`
	FieldMappings  []Mapping       `json:"field_mappings"`
	Summary        Summary         `json:"summary"`
	Gate           Gate            `json:"gate"`
	Artifacts      ArtifactNames   `json:"artifacts"`
}

type ArtifactNames struct {
	Matrix         string `json:"matrix"`
	RollbackPoints string `json:"rollback_points"`
	Snapshots      string `json:"snapshots"`
}
