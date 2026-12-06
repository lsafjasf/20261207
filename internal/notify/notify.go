// Package notify creates notification receipts and enforces reminder
// suppression: once a caller upgrades away from every deprecated symbol,
// repeated reminders stop automatically.
package notify

import (
	"fmt"
	"sort"
	"time"

	"sdkdep/internal/model"
	"sdkdep/internal/store"
)

type Service struct {
	State *store.StateStore
}

// MigratedProjectIDs returns projects that no longer contain any deprecated
// usage point. Those callers have completed the upgrade and must not be
// reminded again.
func MigratedProjectIDs(impacts []model.ProjectImpact) map[string]bool {
	migrated := map[string]bool{}
	for _, impact := range impacts {
		if len(impact.UsagePoints) == 0 {
			migrated[impact.ProjectID] = true
		}
	}
	return migrated
}

// PlanNotification applies suppression rules to a batch and returns the
// receipts that should be sent now, plus the reasons projects were skipped.
type PlanResult struct {
	Receipts []model.Receipt `json:"receipts"`
	Skipped  []SkipReason    `json:"skipped"`
}

type SkipReason struct {
	BatchID   string `json:"batchId"`
	ProjectID string `json:"projectId"`
	Reason    string `json:"reason"`
}

func (n *Service) PlanNotification(batch model.Batch, impacts []model.ProjectImpact,
	runID string) (PlanResult, error) {

	receipts, err := n.State.LoadReceipts()
	if err != nil {
		return PlanResult{}, err
	}

	existing := map[string]model.Receipt{}
	for _, receipt := range receipts {
		existing[receipt.ProjectID] = receipt
	}

	migrated := MigratedProjectIDs(impacts)
	now := n.State.Now()
	result := PlanResult{}

	for _, projectID := range batch.ProjectIDs {
		if migrated[projectID] {
			result.Skipped = append(result.Skipped, SkipReason{
				BatchID:   batch.ID,
				ProjectID: projectID,
				Reason:    "upgraded: deprecated usage points absent, reminders suppressed",
			})
			continue
		}

		if prior, ok := existing[projectID]; ok {
			if prior.Status == "upgraded" {
				result.Skipped = append(result.Skipped, SkipReason{
					BatchID:   batch.ID,
					ProjectID: projectID,
					Reason:    "receipt already marked upgraded; duplicate reminder stopped",
				})
				continue
			}
			prior.RemindCount++
			prior.Status = "reminded"
			prior.SnapshotAt = now
			result.Receipts = append(result.Receipts, prior)
			continue
		}

		impact := findImpact(impacts, projectID)
		receipt := model.Receipt{
			ID:          fmt.Sprintf("rc-%s-%s", runID, projectID),
			BatchID:     batch.ID,
			ProjectID:   projectID,
			Owner:       impact.Owner,
			Channel:     "email+" + impact.Team,
			NotifiedAt:  now,
			RemindCount: 1,
			Status:      "notified",
			SnapshotAt:  now,
		}
		result.Receipts = append(result.Receipts, receipt)
	}

	sort.Slice(result.Receipts, func(i, j int) bool {
		return result.Receipts[i].ProjectID < result.Receipts[j].ProjectID
	})
	return result, nil
}

// Commit persists receipts and writes an immutable JSON snapshot.
func (n *Service) Commit(plan PlanResult) (string, error) {
	receipts, err := n.State.LoadReceipts()
	if err != nil {
		return "", err
	}

	index := map[string]int{}
	for i, receipt := range receipts {
		index[receipt.ProjectID] = i
	}
	for _, receipt := range plan.Receipts {
		if i, ok := index[receipt.ProjectID]; ok {
			receipts[i] = receipt
		} else {
			index[receipt.ProjectID] = len(receipts)
			receipts = append(receipts, receipt)
		}
	}

	sort.Slice(receipts, func(i, j int) bool {
		return receipts[i].ProjectID < receipts[j].ProjectID
	})
	return n.State.SaveReceipts(receipts)
}

// MarkUpgraded flips a receipt to upgraded so all future reminders stop.
func (n *Service) MarkUpgraded(projectID string) (string, error) {
	receipts, err := n.State.LoadReceipts()
	if err != nil {
		return "", err
	}
	for i := range receipts {
		if receipts[i].ProjectID == projectID {
			receipts[i].Status = "upgraded"
			receipts[i].SnapshotAt = n.State.Now()
			return n.State.SaveReceipts(receipts)
		}
	}
	return "", fmt.Errorf("no receipt for project %s", projectID)
}

// ExpireDue flips approved exceptions whose expiry has passed back to open.
func ExpireDue(approvals []model.Approval, now time.Time) []model.Approval {
	for i := range approvals {
		if approvals[i].Status == "approved" && !approvals[i].ExpiresAt.After(now) {
			approvals[i].Status = "expired"
		}
	}
	return approvals
}

func findImpact(impacts []model.ProjectImpact, projectID string) model.ProjectImpact {
	for _, impact := range impacts {
		if impact.ProjectID == projectID {
			return impact
		}
	}
	return model.ProjectImpact{ProjectID: projectID, Owner: "unknown", Team: "unknown"}
}
