package analyzer

import (
	"fmt"
	"runtime"
	"sort"
	"strings"
	"time"

	"schemamatrix/internal/mockhistory"
	"schemamatrix/internal/model"
)

const (
	formatVersion  = "schema-compat-artifacts/v1"
	serviceVersion = "schemamatrix/1.0.0"
	mappingVersion = "field-map-20261207-v1"
)

type Analyzer struct {
	contracts    model.Contracts
	observations model.Observations
	mappings     []model.Mapping
	history      *mockhistory.Source
	now          func() time.Time
}

func New(contracts model.Contracts, observations model.Observations, history *mockhistory.Source) *Analyzer {
	return &Analyzer{
		contracts:    contracts,
		observations: observations,
		mappings:     BuildMappings(contracts),
		history:      history,
		now:          func() time.Time { return time.Now().UTC() },
	}
}

type analyzedCase struct {
	observation  model.Observation
	result       model.Case
	unknownEnums int
	highIssues   int
}

func (a *Analyzer) Analyze() (model.Report, error) {
	cases := make([]analyzedCase, 0, len(a.observations.Observations))
	for _, obs := range a.observations.Observations {
		result, err := a.analyzeCase(obs)
		if err != nil {
			return model.Report{}, err
		}
		unknown := countIssues(result.Issues, "unknown_enum")
		cases = append(cases, analyzedCase{
			observation:  obs,
			result:       result,
			unknownEnums: unknown,
			highIssues:   countSeverity(result.Issues, "high"),
		})
	}

	matrix, clients := a.buildMatrix(cases)
	gate := a.buildGate(clients)
	report := model.Report{
		FormatVersion:  formatVersion,
		GeneratedAt:    a.now(),
		ServiceVersion: serviceVersion,
		GoVersion:      runtime.Version(),
		SchemaVersion:  a.contracts.Target.Name,
		MappingVersion: mappingVersion,
		RunID:          a.observations.RunID,
		Matrix:         matrix,
		FieldMappings:  a.mappings,
		Gate:           gate,
		Artifacts: model.ArtifactNames{
			Matrix:         "compatibility-matrix.json",
			RollbackPoints: "rollback-points.json",
			Snapshots:      "migration-snapshots.json",
		},
	}
	report.Summary = a.summarize(cases, clients, matrix, len(a.mappings))
	return report, nil
}

func (a *Analyzer) analyzeCase(obs model.Observation) (model.Case, error) {
	response, ok := a.history.Replay(obs.RequestID)
	if !ok {
		return model.Case{}, fmt.Errorf("local mock has no historical response for %s", obs.RequestID)
	}
	caseID := strings.ReplaceAll(obs.RequestID, "-", "_")
	historyEvidence := model.Evidence{
		ID:        "EV-HIST-" + obs.RequestID,
		Kind:      "local_mock_history",
		Source:    "local_mock_history",
		RunID:     a.observations.RunID,
		RequestID: obs.RequestID,
		ClientID:  obs.ClientID,
		At:        response.RecordedAt,
		Check:     "replay_local_historical_response",
		Result:    "recorded",
		Detail:    "本地 mock 提供该客户端版本的历史响应，作为运行证据",
		Data: map[string]any{
			"response_bytes":  len(response.Body),
			"response_sha256": response.SHA256,
		},
	}

	fields := make(map[string]any)
	issues := make([]model.Issue, 0)
	quarantined := make([]model.QuarantineValue, 0)
	switch obs.ContractVersion {
	case a.contracts.Source.Name:
		a.mapLegacy(obs.Payload, fields, &issues, &quarantined)
		a.validateTargetEnums(fields, &issues, &quarantined)
		a.validateRequiredTargets(fields, &issues)
	case a.contracts.Target.Name:
		a.copyAndValidateTarget(obs.Payload, fields, &issues, &quarantined)
	default:
		return model.Case{}, fmt.Errorf("unsupported contract %q", obs.ContractVersion)
	}

	unknown := countIssues(issues, "unknown_enum")
	high := countSeverity(issues, "high")
	checkEvidence := model.Evidence{
		ID:        "EV-CHECK-" + obs.RequestID,
		Kind:      "analysis_check",
		Source:    "internal/analyzer",
		RunID:     a.observations.RunID,
		RequestID: obs.RequestID,
		ClientID:  obs.ClientID,
		At:        a.now(),
		Check:     "generate_mapping_and_validate_enums",
		Result:    "passed",
		Detail:    fmt.Sprintf("完成字段映射与枚举校验，发现 %d 个问题", len(issues)),
		Data: map[string]any{
			"issue_count":        len(issues),
			"mapping_count":      len(a.mappings),
			"unknown_enum_count": unknown,
			"client_case":        caseID,
		},
	}
	if high > 0 {
		checkEvidence.Result = "blocked"
	}
	for i := range issues {
		issues[i].EvidenceIDs = []string{checkEvidence.ID, historyEvidence.ID}
	}

	result := model.Case{
		RequestID:  obs.RequestID,
		CapturedAt: obs.CapturedAt,
		RiskLevel:  "low",
		Status:     "compatible",
		Decision:   "allow_compatible",
		Issues:     issues,
		Evidence:   []model.Evidence{historyEvidence, checkEvidence},
		Normalized: &model.Normalized{Contract: a.contracts.Target.Name, Fields: fields},
	}
	if len(quarantined) > 0 {
		result.Quarantined = quarantined
	}
	if obs.ContractVersion == a.contracts.Source.Name && high == 0 {
		result.Status = "translated"
		result.Decision = "translate_legacy"
	}
	if high > 0 {
		result.Status = "blocked"
		result.RiskLevel = "blocked"
		result.Decision = "reject_unknown_enum"
	}
	return result, nil
}

func countIssues(issues []model.Issue, code string) int {
	count := 0
	for _, issue := range issues {
		if issue.Code == code {
			count++
		}
	}
	return count
}

func countSeverity(issues []model.Issue, severity string) int {
	count := 0
	for _, issue := range issues {
		if issue.Severity == severity {
			count++
		}
	}
	return count
}

func readySort(ids []string) []string {
	sort.Strings(ids)
	return ids
}
