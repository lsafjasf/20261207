package app

import (
	"fmt"
	"path/filepath"
	"time"

	"schemamatrix/internal/analyzer"
	"schemamatrix/internal/fixtures"
	"schemamatrix/internal/mockhistory"
	"schemamatrix/internal/model"
	"schemamatrix/internal/persist"
)

type Result struct {
	Report   model.Report
	Snapshot persist.SnapshotRecord
	Rollback persist.RollbackRecord
}

type State struct {
	Report  model.Report
	History *mockhistory.Source
}

func Load(fixturesDir string) (State, error) {
	set, err := fixtures.Load(fixturesDir)
	if err != nil {
		return State{}, err
	}
	history, err := mockhistory.New(set.Observations.Observations)
	if err != nil {
		return State{}, err
	}
	report, err := analyzer.New(set.Contracts, set.Observations, history).Analyze()
	if err != nil {
		return State{}, err
	}
	return State{Report: report, History: history}, nil
}

func Analyze(fixturesDir string) (model.Report, error) {
	state, err := Load(fixturesDir)
	if err != nil {
		return model.Report{}, err
	}
	return state.Report, nil
}

func Run(fixturesDir, outDir string) (Result, error) {
	report, err := Analyze(fixturesDir)
	if err != nil {
		return Result{}, err
	}
	store := persist.New(outDir)
	payload := snapshotPayload(report)
	createdAt := report.Gate.RecordedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	snapshot, err := persist.NewSnapshot(
		"Schema 兼容矩阵迁移快照",
		report.MappingVersion,
		report.SchemaVersion,
		payload,
		createdAt,
	)
	if err != nil {
		return Result{}, fmt.Errorf("build snapshot: %w", err)
	}
	snapshot, err = store.SaveSnapshot(snapshot)
	if err != nil {
		return Result{}, fmt.Errorf("save snapshot: %w", err)
	}

	gateMode := "legacy_translation"
	rollbackLabel := "回退到旧请求翻译路径"
	if report.Gate.Decision == "force_switch_ready" {
		gateMode = "forced_switch"
		rollbackLabel = "回退到强制切换前状态"
	}
	rollback := persist.NewRollback(
		snapshot.ID,
		"event.request.v1",
		report.SchemaVersion,
		report.MappingVersion,
		gateMode,
		rollbackLabel,
		createdAt,
	)
	rollback, err = store.SaveRollback(rollback)
	if err != nil {
		return Result{}, fmt.Errorf("save rollback point: %w", err)
	}

	report.Gate.SnapshotID = snapshot.ID
	report.Gate.RollbackPointID = rollback.ID
	if err := persist.WriteJSON(filepath.Join(outDir, "compatibility-matrix.json"), report); err != nil {
		return Result{}, fmt.Errorf("write compatibility matrix: %w", err)
	}
	return Result{Report: report, Snapshot: snapshot, Rollback: rollback}, nil
}

func snapshotPayload(report model.Report) persist.SnapshotPayload {
	versions := make([]persist.SnapshotVersion, 0, len(report.Matrix))
	for _, row := range report.Matrix {
		versions = append(versions, persist.SnapshotVersion{
			Version:         row.Version,
			ContractVersion: row.ContractVersion,
			RequestKind:     row.RequestKind,
			RiskLevel:       row.RiskLevel,
			Status:          row.Status,
			SampleCount:     row.SampleCount,
			FailureClients:  row.FailureClientIDs,
		})
	}
	return persist.SnapshotPayload{
		GateDecision:      report.Gate.Decision,
		GateReason:        report.Gate.Reason,
		MatrixVersions:    versions,
		BlockingClients:   report.Gate.BlockingClients,
		SufficientClients: report.Gate.SufficientClients,
		Summary:           report.Summary,
	}
}
