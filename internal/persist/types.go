package persist

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"schemamatrix/internal/model"
)

const FormatVersion = "schema-compat-artifacts/v1"

type SnapshotVersion struct {
	Version         string   `json:"version"`
	ContractVersion string   `json:"contract_version"`
	RequestKind     string   `json:"request_kind"`
	RiskLevel       string   `json:"risk_level"`
	Status          string   `json:"status"`
	SampleCount     int      `json:"sample_count"`
	FailureClients  []string `json:"failure_clients"`
}

type SnapshotPayload struct {
	GateDecision      string                   `json:"gate_decision"`
	GateReason        string                   `json:"gate_reason"`
	MatrixVersions    []SnapshotVersion        `json:"matrix_versions"`
	BlockingClients   []model.BlockingClient   `json:"blocking_clients"`
	SufficientClients []model.SufficientClient `json:"sufficient_clients"`
	Summary           model.Summary            `json:"summary"`
}

type SnapshotRecord struct {
	ID             string          `json:"id"`
	DedupeKey      string          `json:"dedupe_key"`
	Checksum       string          `json:"checksum"`
	CreatedAt      time.Time       `json:"created_at"`
	Kind           string          `json:"kind"`
	Label          string          `json:"label"`
	SchemaVersion  string          `json:"schema_version"`
	MappingVersion string          `json:"mapping_version"`
	TargetContract string          `json:"target_contract"`
	GateDecision   string          `json:"gate_decision"`
	Payload        SnapshotPayload `json:"payload"`
}

type SnapshotFile struct {
	FormatVersion string           `json:"format_version"`
	UpdatedAt     time.Time        `json:"updated_at"`
	Records       []SnapshotRecord `json:"records"`
}

type RollbackRecord struct {
	ID             string    `json:"id"`
	DedupeKey      string    `json:"dedupe_key"`
	Checksum       string    `json:"checksum"`
	CreatedAt      time.Time `json:"created_at"`
	SnapshotID     string    `json:"snapshot_id"`
	Label          string    `json:"label"`
	FromContract   string    `json:"from_contract"`
	ToContract     string    `json:"to_contract"`
	MappingVersion string    `json:"mapping_version"`
	GateMode       string    `json:"gate_mode"`
	Status         string    `json:"status"`
	RestoredAt     time.Time `json:"restored_at"`
}

type RollbackFile struct {
	FormatVersion string           `json:"format_version"`
	UpdatedAt     time.Time        `json:"updated_at"`
	Records       []RollbackRecord `json:"records"`
}

func NewSnapshot(
	label string,
	mappingVersion string,
	targetContract string,
	payload SnapshotPayload,
	createdAt time.Time,
) (SnapshotRecord, error) {
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return SnapshotRecord{}, err
	}
	identity := label + "|" + mappingVersion + "|" + targetContract + "|" + string(payloadBytes)
	dedupe := digest(identity)
	checksum := digest(string(payloadBytes))
	return SnapshotRecord{
		ID:             "snap-" + dedupe[:16],
		DedupeKey:      dedupe,
		Checksum:       checksum,
		CreatedAt:      createdAt.UTC(),
		Kind:           "schema-compatibility-migration",
		Label:          label,
		SchemaVersion:  FormatVersion,
		MappingVersion: mappingVersion,
		TargetContract: targetContract,
		GateDecision:   payload.GateDecision,
		Payload:        payload,
	}, nil
}

func NewRollback(
	snapshotID string,
	fromContract string,
	toContract string,
	mappingVersion string,
	gateMode string,
	label string,
	createdAt time.Time,
) RollbackRecord {
	identity := snapshotID + "|" + fromContract + "|" + toContract + "|" + mappingVersion + "|" + gateMode + "|" + label
	dedupe := digest(identity)
	return RollbackRecord{
		ID:             "rb-" + dedupe[:16],
		DedupeKey:      dedupe,
		Checksum:       dedupe,
		CreatedAt:      createdAt.UTC(),
		SnapshotID:     snapshotID,
		Label:          label,
		FromContract:   fromContract,
		ToContract:     toContract,
		MappingVersion: mappingVersion,
		GateMode:       gateMode,
		Status:         "restored",
		RestoredAt:     createdAt.UTC(),
	}
}

func digest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
