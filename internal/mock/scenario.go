package mock

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"

	"reviewdedupe/internal/review"
)

//go:embed testdata/scenario.json
var scenarioBytes []byte

type Scenario struct {
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Lease       review.LeaseRequest `json:"lease"`
	Expected    Expected            `json:"expected"`
	Steps       []Step              `json:"steps"`
}

type Expected struct {
	CanonicalComments    int `json:"canonical_comments"`
	Executions           int `json:"executions"`
	CreatedComments      int `json:"created_comments"`
	MigratedComments     int `json:"migrated_comments"`
	StaleReferences      int `json:"stale_references"`
	AnchorHistoryRecords int `json:"anchor_history_records"`
	DuplicateActions     int `json:"duplicate_actions"`
}

type Step struct {
	Name       string            `json:"name"`
	Submission review.Submission `json:"submission"`
}

type StepResult struct {
	Name         string              `json:"name"`
	SubmissionID string              `json:"submission_id"`
	Report       *review.ApplyReport `json:"report"`
}

type Result struct {
	Scenario string        `json:"scenario"`
	Lease    *review.Lease `json:"lease,omitempty"`
	Steps    []StepResult  `json:"steps"`
	Stats    review.Stats  `json:"stats"`
}

func Load() (*Scenario, error) {
	var scenario Scenario
	if err := json.Unmarshal(scenarioBytes, &scenario); err != nil {
		return nil, fmt.Errorf("parse embedded mock scenario: %w", err)
	}
	if len(scenario.Steps) == 0 {
		return nil, fmt.Errorf("mock scenario has no steps")
	}
	return &scenario, nil
}

func Run(ctx context.Context, service *review.Service) (*Result, error) {
	scenario, err := Load()
	if err != nil {
		return nil, err
	}
	lease, err := service.AcquireLease(scenario.Lease)
	if err != nil {
		return nil, fmt.Errorf("acquire mock lease: %w", err)
	}
	result := &Result{
		Scenario: scenario.Name,
		Lease:    lease,
		Steps:    make([]StepResult, 0, len(scenario.Steps)),
	}
	for index := range scenario.Steps {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		step := scenario.Steps[index]
		submission := step.Submission
		if submission.LeaseID == "" {
			submission.LeaseID = lease.ID
		}
		report, err := service.ApplySubmission(submission)
		if err != nil {
			return result, fmt.Errorf("step %s: %w", step.Name, err)
		}
		result.Steps = append(result.Steps, StepResult{
			Name:         step.Name,
			SubmissionID: submission.ID,
			Report:       report,
		})
	}
	snapshot := service.Snapshot()
	result.Stats = snapshot.Stats
	return result, nil
}

func VerifyExpected(result *Result, scenario *Scenario) []string {
	var problems []string
	stats := result.Stats
	if stats.Comments != scenario.Expected.CanonicalComments {
		problems = append(problems, fmt.Sprintf("canonical comments: got %d want %d", stats.Comments, scenario.Expected.CanonicalComments))
	}
	if stats.Executions != scenario.Expected.Executions {
		problems = append(problems, fmt.Sprintf("executions: got %d want %d", stats.Executions, scenario.Expected.Executions))
	}
	if stats.StaleReferences != scenario.Expected.StaleReferences {
		problems = append(problems, fmt.Sprintf("stale references: got %d want %d", stats.StaleReferences, scenario.Expected.StaleReferences))
	}
	if stats.AnchorHistoryRecords != scenario.Expected.AnchorHistoryRecords {
		problems = append(problems, fmt.Sprintf("anchor history: got %d want %d", stats.AnchorHistoryRecords, scenario.Expected.AnchorHistoryRecords))
	}
	var migrated, duplicateActions, created int
	for _, step := range result.Steps {
		if step.Report == nil {
			continue
		}
		created += step.Report.Created
		migrated += step.Report.Migrated
		duplicateActions += step.Report.DuplicateActions
	}
	if created != scenario.Expected.CreatedComments {
		problems = append(problems, fmt.Sprintf("created comments: got %d want %d", created, scenario.Expected.CreatedComments))
	}
	if migrated != scenario.Expected.MigratedComments {
		problems = append(problems, fmt.Sprintf("migrated comments: got %d want %d", migrated, scenario.Expected.MigratedComments))
	}
	if duplicateActions != scenario.Expected.DuplicateActions {
		problems = append(problems, fmt.Sprintf("duplicate actions: got %d want %d", duplicateActions, scenario.Expected.DuplicateActions))
	}
	return problems
}

func Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /scenario.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write(scenarioBytes)
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write(scenarioBytes)
	})
	return mux
}
