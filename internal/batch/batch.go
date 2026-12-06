// Package batch divides impacted projects into notification batches based on
// call-volume tier, SDK version and owning team contact.
package batch

import (
	"fmt"
	"sort"
	"time"

	"sdkdep/internal/model"
)

type groupKey struct {
	Owner      string
	SDKVersion string
	Tier       string
}

// Plan builds deterministic batches from project impacts. Higher-risk and
// higher-volume projects are planned first so notifications reach the most
// exposed callers earliest.
func Plan(impacts []model.ProjectImpact, runID string, now time.Time) []model.Batch {
	groups := map[groupKey][]model.ProjectImpact{}
	for _, impact := range impacts {
		if len(impact.UsagePoints) == 0 {
			continue
		}
		key := groupKey{
			Owner:      impact.Owner,
			SDKVersion: highestVersion(impact.Versions),
			Tier:       volumeTier(impact.TotalCalls),
		}
		groups[key] = append(groups[key], impact)
	}

	keys := make([]groupKey, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].Tier != keys[j].Tier {
			return tierRank(keys[i].Tier) > tierRank(keys[j].Tier)
		}
		if keys[i].Owner != keys[j].Owner {
			return keys[i].Owner < keys[j].Owner
		}
		return keys[i].SDKVersion > keys[j].SDKVersion
	})

	batches := make([]model.Batch, 0, len(keys))
	for i, key := range keys {
		members := groups[key]
		sort.Slice(members, func(a, b int) bool {
			return members[a].RiskScore > members[b].RiskScore
		})

		projectIDs := make([]string, 0, len(members))
		var calls int64
		highestRisk := "low"
		for _, member := range members {
			projectIDs = append(projectIDs, member.ProjectID)
			calls += member.TotalCalls
			if riskRank(member.RiskLevel) > riskRank(highestRisk) {
				highestRisk = member.RiskLevel
			}
		}

		batches = append(batches, model.Batch{
			ID:           fmt.Sprintf("%s-b%02d", runID, i+1),
			Tier:         key.Tier,
			Owner:        key.Owner,
			SDKVersion:   key.SDKVersion,
			RiskLevel:    highestRisk,
			ProjectIDs:   projectIDs,
			ProjectCount: len(projectIDs),
			TotalCalls:   calls,
			Notified:     false,
			CreatedAt:    now,
		})
	}
	return batches
}

func volumeTier(calls int64) string {
	switch {
	case calls >= 1_000_000:
		return "tier-1-critical-volume"
	case calls >= 200_000:
		return "tier-2-high-volume"
	default:
		return "tier-3-standard"
	}
}

func tierRank(tier string) int {
	switch tier {
	case "tier-1-critical-volume":
		return 3
	case "tier-2-high-volume":
		return 2
	default:
		return 1
	}
}

func riskRank(level string) int {
	switch level {
	case "critical":
		return 4
	case "high":
		return 3
	case "medium":
		return 2
	default:
		return 1
	}
}

func highestVersion(versions []string) string {
	if len(versions) == 0 {
		return "unknown"
	}
	sorted := append([]string(nil), versions...)
	sort.Strings(sorted)
	return sorted[len(sorted)-1]
}

// QueryResult is the per-batch view returned to callers, including the
// affected projects with enough detail to act on each notification.
type QueryResult struct {
	Batch   model.Batch           `json:"batch"`
	Impacts []model.ProjectImpact `json:"impacts"`
}

func Query(batches []model.Batch, impacts []model.ProjectImpact) []QueryResult {
	byID := map[string]model.ProjectImpact{}
	for _, impact := range impacts {
		byID[impact.ProjectID] = impact
	}

	results := make([]QueryResult, 0, len(batches))
	for _, batch := range batches {
		view := QueryResult{Batch: batch}
		for _, projectID := range batch.ProjectIDs {
			if impact, ok := byID[projectID]; ok {
				view.Impacts = append(view.Impacts, impact)
			}
		}
		results = append(results, view)
	}
	return results
}
