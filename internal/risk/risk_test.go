package risk

import (
	"testing"

	"sdkdep/internal/model"
)

func TestAssessScoresHighVolumeAndSeverity(t *testing.T) {
	project := model.Project{
		ID: "svc-x", Name: "x", Owner: "o", Team: "t", GoVer: "1.20",
	}
	points := []model.UsagePoint{
		{ProjectID: "svc-x", Symbol: "crypto/tls.VersionSSL30"},
		{ProjectID: "svc-x", Symbol: "crypto/tls.VersionSSL30"},
	}
	catalog := []model.DeprecatedItem{
		{
			Symbol:       "crypto/tls.VersionSSL30",
			Severity:     model.SeverityHigh,
			MinGoVersion: "1.0",
		},
	}
	samples := []model.VersionSample{
		{ProjectID: "svc-x", SDKVersion: "std-1.20.0", CallVolume: 1_500_000},
	}

	impact := Assess(project, points, catalog, samples)
	if impact.MaxSeverity != model.SeverityHigh {
		t.Fatalf("severity = %s, want high", impact.MaxSeverity)
	}
	if impact.TotalCalls != 1_500_000 {
		t.Fatalf("calls = %d", impact.TotalCalls)
	}
	if impact.RiskLevel != "critical" {
		t.Fatalf("level = %s, want critical, score %d", impact.RiskLevel, impact.RiskScore)
	}
}

func TestAssessFlagsUpgradeBlock(t *testing.T) {
	project := model.Project{ID: "svc-y", GoVer: "1.19"}
	points := []model.UsagePoint{{ProjectID: "svc-y", Symbol: "runtime.SetFinalizer (overuse)"}}
	catalog := []model.DeprecatedItem{
		{
			Symbol:       "runtime.SetFinalizer (overuse)",
			Severity:     model.SeverityMedium,
			MinGoVersion: "1.24",
			Replacement:  "weak.Pointer",
		},
	}

	impact := Assess(project, points, catalog, nil)
	if impact.UpgradeBlock == "" {
		t.Fatalf("expected upgrade block for Go 1.19 project")
	}
}

func TestAssessCleanProjectStaysLow(t *testing.T) {
	project := model.Project{ID: "svc-clean", GoVer: "1.24"}
	impact := Assess(project, nil, nil, nil)
	if len(impact.UsagePoints) != 0 || impact.RiskLevel != "low" {
		t.Fatalf("clean project should be low risk, got %+v", impact)
	}
}
