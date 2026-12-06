package analyzer_test

import (
	"path/filepath"
	"testing"

	"schemamatrix/internal/analyzer"
	"schemamatrix/internal/fixtures"
	"schemamatrix/internal/mockhistory"
	"schemamatrix/internal/model"
)

func loadReport(t *testing.T) model.Report {
	t.Helper()
	set, err := fixtures.Load(filepath.Join("..", "..", "fixtures"))
	if err != nil {
		t.Fatalf("load fixtures: %v", err)
	}
	history, err := mockhistory.New(set.Observations.Observations)
	if err != nil {
		t.Fatalf("build local mock history: %v", err)
	}
	report, err := analyzer.New(set.Contracts, set.Observations, history).Analyze()
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	return report
}

func TestMatrixCoversLegacyNewAndMissingEnums(t *testing.T) {
	report := loadReport(t)
	kinds := make(map[string]bool)
	for _, row := range report.Matrix {
		kinds[row.RequestKind] = true
		if len(row.Evidence) == 0 {
			t.Fatalf("version %s has no runtime evidence", row.Version)
		}
		if row.RiskLevel == "" || row.Status == "" {
			t.Fatalf("version %s is missing risk or status", row.Version)
		}
	}
	for _, kind := range []string{"legacy_request", "new_contract", "missing_enum"} {
		if !kinds[kind] {
			t.Fatalf("matrix does not cover request kind %s", kind)
		}
	}
	if len(report.Matrix) != 5 {
		t.Fatalf("got %d versions, want 5", len(report.Matrix))
	}
}

func TestFieldMappingsGeneratedFromContracts(t *testing.T) {
	report := loadReport(t)
	if len(report.FieldMappings) != 15 {
		t.Fatalf("got %d mappings, want 15", len(report.FieldMappings))
	}
	var enumRemap, targetOnly bool
	for _, mapping := range report.FieldMappings {
		switch mapping.Transform {
		case "enum_remap":
			enumRemap = len(mapping.EnumMap) > 0
		case "new_contract_field":
			targetOnly = true
		}
	}
	if !enumRemap || !targetOnly {
		t.Fatalf("mappings must include enum remap and new target fields")
	}
}

func TestUnknownEnumIsQuarantinedWithoutDefault(t *testing.T) {
	report := loadReport(t)
	client := findClient(t, report, "client-legacy-enum")
	if client.Compatible || client.Status != "blocked" || client.Decision != "reject_unknown_enum" {
		t.Fatalf("client should be blocked: %+v", client)
	}
	if len(client.Cases) != 1 {
		t.Fatalf("got %d cases, want 1", len(client.Cases))
	}
	blockedCase := client.Cases[0]
	if len(blockedCase.Quarantined) != 3 {
		t.Fatalf("got %d quarantined values, want 3", len(blockedCase.Quarantined))
	}
	if blockedCase.Normalized == nil {
		t.Fatal("blocked case should keep partial normalized fields")
	}
	for _, path := range []string{"eventType", "regionCode", "source"} {
		if _, exists := blockedCase.Normalized.Fields[path]; exists {
			t.Fatalf("unknown enum field %s must not be replaced by a default", path)
		}
	}
	for _, issue := range blockedCase.Issues {
		if issue.Code != "unknown_enum" {
			t.Fatalf("unexpected issue code %s", issue.Code)
		}
		if issue.Action != "quarantine_unknown_enum" || len(issue.EvidenceIDs) != 2 {
			t.Fatalf("unknown enum issue must link quarantine runtime evidence: %+v", issue)
		}
	}
	if report.Summary.UnknownEnumCount != 7 {
		t.Fatalf("got %d unknown enums, want 7", report.Summary.UnknownEnumCount)
	}
}

func TestInsufficientLegacySamplesDeferForcedSwitch(t *testing.T) {
	report := loadReport(t)
	gate := report.Gate
	if gate.Decision != "defer_forced_switch" || gate.RiskLevel != "high" {
		t.Fatalf("unexpected gate decision: %+v", gate)
	}
	if len(gate.BlockingClients) != 2 || len(gate.SufficientClients) != 1 {
		t.Fatalf("unexpected gate clients: blocking=%d sufficient=%d", len(gate.BlockingClients), len(gate.SufficientClients))
	}
	if gate.BlockingClients[0].ClientID != "client-legacy-enum" ||
		gate.BlockingClients[1].ClientID != "client-pos-old" {
		t.Fatalf("failed clients not located in stable order: %+v", gate.BlockingClients)
	}
	if gate.BlockingClients[1].SampleCount != 1 || gate.BlockingClients[1].MinimumSamples != 3 {
		t.Fatalf("sample insufficiency not represented: %+v", gate.BlockingClients[1])
	}
	if len(gate.Evidence) != 2 {
		t.Fatalf("got %d gate evidence items, want 2", len(gate.Evidence))
	}
}

func TestVersionRiskAndEvidence(t *testing.T) {
	report := loadReport(t)
	row := findVersion(t, report, "1.2.0")
	if row.RiskLevel != "medium" || row.Status != "insufficient_samples" {
		t.Fatalf("unexpected 1.2.0 risk: %+v", row)
	}
	var historyEvidence bool
	for _, evidence := range row.Evidence {
		if evidence.Kind == "local_mock_history" && evidence.Data["response_bytes"].(int) > 0 {
			historyEvidence = true
		}
	}
	if !historyEvidence {
		t.Fatal("version query result does not include local mock history evidence")
	}
	failureRow := findVersion(t, report, "1.7.0")
	if failureRow.RiskLevel != "blocked" || len(failureRow.FailureClientIDs) != 1 ||
		failureRow.FailureClientIDs[0] != "client-legacy-enum" {
		t.Fatalf("failing client not located on version row: %+v", failureRow)
	}
}

func findVersion(t *testing.T, report model.Report, version string) model.MatrixVersion {
	t.Helper()
	for _, row := range report.Matrix {
		if row.Version == version {
			return row
		}
	}
	t.Fatalf("version %s not found", version)
	return model.MatrixVersion{}
}

func findClient(t *testing.T, report model.Report, clientID string) model.ClientReport {
	t.Helper()
	for _, row := range report.Matrix {
		for _, client := range row.ClientReports {
			if client.ClientID == clientID {
				return client
			}
		}
	}
	t.Fatalf("client %s not found", clientID)
	return model.ClientReport{}
}
