// Package app wires the deprecation pipeline together: local mock evidence,
// AST scanning, risk assessment, batching, notification, approvals and the
// final decommission gate.
package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"sdkdep/internal/approval"
	"sdkdep/internal/batch"
	"sdkdep/internal/gate"
	"sdkdep/internal/model"
	"sdkdep/internal/notify"
	"sdkdep/internal/risk"
	"sdkdep/internal/scanner"
	"sdkdep/internal/store"
)

type Paths struct {
	Workspace   string
	TestData    string
	StateDir    string
	SnapshotDir string
	ArtifactDir string
}

type App struct {
	Paths Paths
	Now   time.Time
	RunID string

	mock  *store.MockStore
	state *store.StateStore
}

func New(paths Paths, now time.Time, runID string) *App {
	state := store.NewStateStore(paths.StateDir, paths.SnapshotDir)
	state.Clock = func() time.Time { return now }
	return &App{
		Paths: paths,
		Now:   now,
		RunID: runID,
		mock:  store.NewMockStore(paths.TestData, state),
		state: state,
	}
}

// LoadEvidence reads the catalog, projects and multi-version call samples.
// Unknown sample fields are parked in the pending review store.
func (a *App) LoadEvidence() ([]model.DeprecatedItem, []model.Project, []model.VersionSample, error) {
	catalog, err := a.mock.Catalog()
	if err != nil {
		return nil, nil, nil, err
	}
	projects, err := a.mock.Projects()
	if err != nil {
		return nil, nil, nil, err
	}
	samples, err := a.mock.CallSamples()
	if err != nil {
		return nil, nil, nil, err
	}
	return catalog, projects, samples, nil
}

// Scan runs the AST scanner over every project and assesses upgrade risk.
func (a *App) Scan() ([]model.ProjectImpact, error) {
	catalog, projects, samples, err := a.LoadEvidence()
	if err != nil {
		return nil, err
	}

	scan := scanner.New(catalog)
	samplesByProject := map[string][]model.VersionSample{}
	for _, sample := range samples {
		samplesByProject[sample.ProjectID] = append(samplesByProject[sample.ProjectID], sample)
	}

	impacts := make([]model.ProjectImpact, 0, len(projects))
	for _, project := range projects {
		points, err := scan.ScanProject(a.Paths.Workspace, project)
		if err != nil {
			return nil, fmt.Errorf("scan %s: %w", project.ID, err)
		}
		impacts = append(impacts, risk.Assess(
			project, points, catalog, samplesByProject[project.ID]))
	}

	if err := a.writeArtifact("impact_report.json", impacts); err != nil {
		return nil, err
	}
	return impacts, nil
}

// PlanBatches groups impacted projects and emits the per-batch query output.
func (a *App) PlanBatches(impacts []model.ProjectImpact) ([]model.Batch, []batch.QueryResult, error) {
	batches := batch.Plan(impacts, a.RunID, a.Now)
	results := batch.Query(batches, impacts)
	if err := a.writeArtifact("batches.json", batches); err != nil {
		return nil, nil, err
	}
	if err := a.writeArtifact("batch_query.json", results); err != nil {
		return nil, nil, err
	}
	return batches, results, nil
}

// Notify sends one notification round and snapshots the receipts.
func (a *App) Notify(batches []model.Batch, impacts []model.ProjectImpact) (notify.PlanResult, string, error) {
	service := notify.Service{State: a.state}
	merged := notify.PlanResult{}

	for _, item := range batches {
		plan, err := service.PlanNotification(item, impacts, a.RunID)
		if err != nil {
			return notify.PlanResult{}, "", err
		}
		merged.Receipts = append(merged.Receipts, plan.Receipts...)
		merged.Skipped = append(merged.Skipped, plan.Skipped...)
	}

	snapshot, err := service.Commit(merged)
	if err != nil {
		return notify.PlanResult{}, "", err
	}
	if err := a.writeArtifact("notification_plan.json", merged); err != nil {
		return notify.PlanResult{}, "", err
	}
	return merged, snapshot, nil
}

func (a *App) ApprovalService() *approval.Service {
	return &approval.Service{State: a.state}
}

// EvaluateGate computes and persists the final decommission decision.
func (a *App) EvaluateGate(impacts []model.ProjectImpact) (model.GateReport, error) {
	approvals, err := a.state.LoadApprovals()
	if err != nil {
		return model.GateReport{}, err
	}
	approvals = notify.ExpireDue(approvals, a.Now)
	report := gate.Evaluate(impacts, approvals, func() time.Time { return a.Now })
	if err := a.writeArtifact("gate_report.json", report); err != nil {
		return model.GateReport{}, err
	}
	return report, nil
}

func (a *App) LoadImpacts() ([]model.ProjectImpact, error) {
	path := filepath.Join(a.Paths.ArtifactDir, "impact_report.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var impacts []model.ProjectImpact
	if err := json.Unmarshal(data, &impacts); err != nil {
		return nil, err
	}
	return impacts, nil
}

func (a *App) writeArtifact(name string, value any) error {
	path := filepath.Join(a.Paths.ArtifactDir, name)
	if err := os.MkdirAll(a.Paths.ArtifactDir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func (a *App) State() *store.StateStore {
	return a.state
}
