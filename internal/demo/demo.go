package demo

import (
	"context"
	"fmt"
	"os"
	"time"

	"reviewdedupe/internal/mock"
	"reviewdedupe/internal/review"
)

type Options struct {
	StatePath    string
	SnapshotPath string
	ReportPath   string
	ResetState   bool
}

type Report struct {
	GeneratedAt  time.Time    `json:"generated_at"`
	ScenarioName string       `json:"scenario_name"`
	Result       *mock.Result `json:"result"`
	Problems     []string     `json:"problems"`
	StatePath    string       `json:"state_path"`
	SnapshotPath string       `json:"snapshot_path"`
	ReportPath   string       `json:"report_path"`
}

func Run(ctx context.Context, options Options) (*Report, error) {
	if options.StatePath == "" {
		options.StatePath = "data/reviewdedupe.json"
	}
	if options.SnapshotPath == "" {
		options.SnapshotPath = "artifacts/review-snapshot.json"
	}
	if options.ReportPath == "" {
		options.ReportPath = "artifacts/mock-demo-report.json"
	}
	if options.ResetState {
		if err := os.Remove(options.StatePath); err != nil && !os.IsNotExist(err) {
			return nil, fmt.Errorf("reset demo state: %w", err)
		}
	}

	service, err := review.NewService(review.NewStore(options.StatePath))
	if err != nil {
		return nil, err
	}
	scenario, err := mock.Load()
	if err != nil {
		return nil, err
	}
	result, err := mock.Run(ctx, service)
	if err != nil {
		return nil, err
	}
	problems := mock.VerifyExpected(result, scenario)

	if err := service.WriteSnapshotFile(options.SnapshotPath); err != nil {
		return nil, fmt.Errorf("write snapshot: %w", err)
	}
	report := &Report{
		GeneratedAt:  time.Now().UTC(),
		ScenarioName: scenario.Name,
		Result:       result,
		Problems:     problems,
		StatePath:    options.StatePath,
		SnapshotPath: options.SnapshotPath,
		ReportPath:   options.ReportPath,
	}
	if err := review.WriteJSONFile(options.ReportPath, report); err != nil {
		return report, fmt.Errorf("write demo report: %w", err)
	}
	if len(problems) > 0 {
		return report, fmt.Errorf("mock expectation mismatch: %s", joinProblems(problems))
	}
	return report, nil
}

func joinProblems(problems []string) string {
	result := ""
	for index, problem := range problems {
		if index > 0 {
			result += "; "
		}
		result += problem
	}
	return result
}
