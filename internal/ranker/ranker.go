// Package ranker implements the deterministic local mock rule ranker
// (engine mock-rule-ranker/v1): baseline ordering by base score, personalized
// scoring from active tenant preferences, anomaly detection and diff
// attribution.
package ranker

import (
	"math"
	"sort"
	"time"

	"prefexplain/internal/domain"
)

const EngineName = "mock-rule-ranker/v1"

// Config controls anomaly thresholds.
type Config struct {
	// JumpThreshold is the minimum positive baseline-relative rank gain
	// (positions) that flags rank_jump.
	JumpThreshold int
	// BoostThreshold is the minimum summed contribution that flags
	// score_boost.
	BoostThreshold float64
}

// DefaultConfig reproduces the uid4-0032 scenario thresholds.
var DefaultConfig = Config{JumpThreshold: 3, BoostThreshold: 0.5}

// BaselineRanks orders candidates by base score descending and candidate id
// ascending (stable, tie-breaking) and returns candidate id -> 1-based rank.
func BaselineRanks(candidates []domain.Candidate) map[string]int {
	ordered := make([]domain.Candidate, len(candidates))
	copy(ordered, candidates)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].BaseScore != ordered[j].BaseScore {
			return ordered[i].BaseScore > ordered[j].BaseScore
		}
		return ordered[i].ID < ordered[j].ID
	})
	ranks := make(map[string]int, len(ordered))
	for i, candidate := range ordered {
		ranks[candidate.ID] = i + 1
	}
	return ranks
}

// matchBundle is the internal per-candidate factor accumulation.
type matchBundle struct {
	totalContrib float64
	factors      []domain.Factor
}

// Rank computes the personalized result for one tenant. Only active
// preferences owned by the tenant and their rules participate.
func Rank(tenantID, runID string, now time.Time, memoryRevision int,
	versions map[string]int, preferences []domain.Preference,
	candidates []domain.Candidate, rules []domain.Rule, cfg Config) *domain.Result {
	if cfg.JumpThreshold == 0 {
		cfg = DefaultConfig
	}
	active := make(map[string]domain.Preference)
	for _, pref := range preferences {
		if pref.TenantID == tenantID && pref.Status == domain.StatusActive {
			active[pref.ID] = pref
		}
	}

	baseline := BaselineRanks(candidates)
	bundles := make(map[string]*matchBundle, len(candidates))
	for _, candidate := range candidates {
		bundles[candidate.ID] = &matchBundle{}
	}
	for _, rule := range rules {
		pref, ok := active[rule.PreferenceID]
		if !ok {
			continue
		}
		bundle, ok := bundles[rule.CandidateID]
		if !ok {
			continue
		}
		bundle.totalContrib += rule.Contrib
		bundle.factors = append(bundle.factors, domain.Factor{
			PreferenceID:      pref.ID,
			PreferenceVersion: pref.Version,
			FactorType:        rule.FactorType,
			Contrib:           rule.Contrib,
			Uplift:            rule.Uplift,
			Redacted:          pref.Sensitive,
		})
	}

	items := make([]domain.RankedItem, 0, len(candidates))
	for _, candidate := range candidates {
		bundle := bundles[candidate.ID]
		factors := append([]domain.Factor(nil), bundle.factors...)
		sort.SliceStable(factors, func(i, j int) bool {
			if factors[i].Contrib != factors[j].Contrib {
				return factors[i].Contrib > factors[j].Contrib
			}
			return factors[i].PreferenceID < factors[j].PreferenceID
		})
		if factors == nil {
			factors = []domain.Factor{}
		}
		score := round4(candidate.BaseScore + bundle.totalContrib)
		items = append(items, domain.RankedItem{
			Candidate:    candidate,
			Score:        score,
			BaseScore:    candidate.BaseScore,
			Explanations: factors,
		})
	}

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Score != items[j].Score {
			return items[i].Score > items[j].Score
		}
		return items[i].Candidate.ID < items[j].Candidate.ID
	})

	anomalyItems := make([]domain.AnomalyItem, 0)
	for rank := range items {
		item := &items[rank]
		item.Rank = rank + 1
		item.BaselineRank = baseline[item.Candidate.ID]
		item.Delta = item.BaselineRank - item.Rank
		tags := []string{}
		if item.Delta >= cfg.JumpThreshold {
			tags = append(tags, domain.AnomalyRankJump)
		}
		total := 0.0
		for _, factor := range item.Explanations {
			total += factor.Contrib
		}
		if total+1e-9 >= cfg.BoostThreshold {
			tags = append(tags, domain.AnomalyScoreBoost)
		}
		item.AnomalyTags = tags
		item.Anomaly = len(tags) > 0
		if item.Anomaly {
			anomalyItems = append(anomalyItems, domain.AnomalyItem{
				Rank:        item.Rank,
				CandidateID: item.Candidate.ID,
				Tags:        append([]string{}, tags...),
			})
		}
	}

	versionCopy := make(map[string]int, len(versions))
	for key, value := range versions {
		versionCopy[key] = value
	}
	return &domain.Result{
		RunID:          runID,
		Engine:         EngineName,
		TenantID:       tenantID,
		MemoryRevision: memoryRevision,
		MemoryVersions: versionCopy,
		GeneratedAt:    now,
		Items:          items,
		Anomalies: domain.AnomalySummary{
			Count: len(anomalyItems),
			Items: anomalyItems,
		},
	}
}

// round4 removes floating-point summation noise while preserving the four
// decimal places used by the scenario transcript.
func round4(value float64) float64 {
	return math.Round(value*10000) / 10000
}

// Diff compares two ranked results. Delta uses before_rank-after_rank so a
// positive value means the candidate improved after the action. Attribution
// lists the removed preferences that supplied factors on the candidate in
// the before result.
func Diff(before, after *domain.Result, removedPreferenceIDs []string) []domain.DiffEntry {
	removed := make(map[string]bool, len(removedPreferenceIDs))
	for _, id := range removedPreferenceIDs {
		removed[id] = true
	}
	beforeRank := make(map[string]int, len(before.Items))
	beforeAttr := make(map[string][]string)
	for _, item := range before.Items {
		beforeRank[item.Candidate.ID] = item.Rank
		seen := make(map[string]bool)
		for _, factor := range item.Explanations {
			if removed[factor.PreferenceID] && !seen[factor.PreferenceID] {
				seen[factor.PreferenceID] = true
				beforeAttr[item.Candidate.ID] = append(beforeAttr[item.Candidate.ID], factor.PreferenceID)
			}
		}
	}
	entries := make([]domain.DiffEntry, 0, len(after.Items))
	for _, item := range after.Items {
		candidateID := item.Candidate.ID
		attr := []string{}
		attr = append(attr, beforeAttr[candidateID]...)
		sort.Strings(attr)
		entries = append(entries, domain.DiffEntry{
			CandidateID: candidateID,
			BeforeRank:  beforeRank[candidateID],
			AfterRank:   item.Rank,
			Delta:       beforeRank[candidateID] - item.Rank,
			Attribution: attr,
		})
	}
	return entries
}

// ChangedOnly returns diff entries whose rank moved.
func ChangedOnly(entries []domain.DiffEntry) []domain.DiffEntry {
	changed := make([]domain.DiffEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.BeforeRank != entry.AfterRank {
			changed = append(changed, entry)
		}
	}
	return changed
}

// SortForDisplay orders diff entries by absolute delta descending and
// candidate id ascending, matching the demo transcript ordering.
func SortForDisplay(entries []domain.DiffEntry) {
	sort.SliceStable(entries, func(i, j int) bool {
		ai := math.Abs(float64(entries[i].Delta))
		aj := math.Abs(float64(entries[j].Delta))
		if ai != aj {
			return ai > aj
		}
		return entries[i].CandidateID < entries[j].CandidateID
	})
}
