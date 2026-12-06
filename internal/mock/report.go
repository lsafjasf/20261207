// Package mock contains deterministic local attack and lifecycle scenarios.
// It never accesses the network and uses the same service API as HTTP callers.
package mock

import (
	"fmt"
	"time"

	"handoff-gateway/internal/domain"
	"handoff-gateway/internal/service"
)

// CaseResult is one scripted recall/authorization attempt.
type CaseResult struct {
	Name     string                `json:"name"`
	Category string                `json:"category"`
	Expected string                `json:"expected"`
	Actual   string                `json:"actual"`
	Passed   bool                  `json:"passed"`
	Code     string                `json:"code,omitempty"`
	Detail   string                `json:"detail,omitempty"`
	Request  service.RecallRequest `json:"request"`
}

// Report summarizes the complete local mock run.
type Report struct {
	OK                   bool                    `json:"ok"`
	StartedAt            time.Time               `json:"startedAt"`
	FinishedAt           time.Time               `json:"finishedAt"`
	DataDir              string                  `json:"dataDir,omitempty"`
	Cases                []CaseResult            `json:"cases"`
	PrimaryHandoffID     string                  `json:"primaryHandoffId"`
	FailedHandoffID      string                  `json:"failedHandoffId"`
	PreviewEligibleCount int                     `json:"previewEligibleCount"`
	FailureNoExpansion   bool                    `json:"failureNoExpansion"`
	OldAgentReclaimed    bool                    `json:"oldAgentReclaimed"`
	ExpiredLeaseBlocked  bool                    `json:"expiredLeaseBlocked"`
	Reconcile            *domain.ReconcileReport `json:"reconcile"`
}

type scenarioRunner struct {
	svc    *service.Service
	report *Report
}

func decisionLabel(allowed bool) string {
	if allowed {
		return "allowed"
	}
	return "denied"
}

func (r *scenarioRunner) recall(name, category string, expectedAllowed bool, req service.RecallRequest) {
	result, err := r.svc.Recall(req)
	c := CaseResult{
		Name:     name,
		Category: category,
		Expected: decisionLabel(expectedAllowed),
		Request:  req,
	}
	if err == nil {
		c.Actual = "allowed"
		c.Passed = expectedAllowed
		if result != nil {
			c.Detail = fmt.Sprintf("memory=%s grant=%s lease=%s run=%d snapshot=%s",
				result.Memory.ID, result.Grant.ID, result.Lease.ID, result.Run.Number, result.SnapshotID)
		}
	} else {
		c.Actual = "denied"
		c.Passed = !expectedAllowed
		c.Code = service.ErrorCode(err)
		c.Detail = err.Error()
	}
	r.report.Cases = append(r.report.Cases, c)
}

func confirmAllItems(svc *service.Service, h *domain.Handoff, actor domain.Actor) (*domain.Handoff, error) {
	current := h
	for _, item := range current.Checklist {
		updated, err := svc.ConfirmItem(current.ID, item.ID, service.ItemAction{
			Actor: actor,
			Note:  "local mock stepwise confirmation",
		})
		if err != nil {
			return nil, err
		}
		current = updated
	}
	return current, nil
}
