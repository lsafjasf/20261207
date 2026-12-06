package engine

import (
	"fmt"
	"strings"
	"time"

	"flaky-evidence/internal/model"
)

const (
	DecisionConfirmedFlaky = "confirmed_flaky"
	DecisionFalsePositive  = "false_positive"
	DecisionFixed          = "fixed"
	DecisionAcceptedRisk   = "accepted_risk"
	DecisionQuarantined    = "quarantined"
)

var decisionStates = map[string]string{
	DecisionConfirmedFlaky: "disposition_recorded",
	DecisionFalsePositive:  "dismissed",
	DecisionFixed:          "resolved",
	DecisionAcceptedRisk:   "accepted_risk",
	DecisionQuarantined:    "quarantined",
}

// RecordDisposition stores a human decision. It never upgrades a flaky
// campaign to an automatic pass.
func RecordDisposition(c *model.Campaign, decision, actor, reason, campaignSHA string, at time.Time) (*model.Disposition, error) {
	decision = strings.TrimSpace(decision)
	if decision == "" {
		return nil, fmt.Errorf("disposition decision is required")
	}
	state, ok := decisionStates[decision]
	if !ok {
		return nil, fmt.Errorf("unknown disposition decision %q", decision)
	}
	if strings.EqualFold(decision, "auto_pass") || strings.EqualFold(decision, "passed") {
		return nil, fmt.Errorf("flaky or failed evidence cannot be auto-marked as passed")
	}
	if actor == "" {
		actor = "unknown-operator"
	}
	d := &model.Disposition{
		ID:              DispositionID(at),
		CampaignID:      c.ID,
		Decision:        decision,
		Actor:           actor,
		Reason:          reason,
		RecordedAt:      at.UTC(),
		AutoVerdict:     c.Verdict,
		HandlingState:   state,
		CampaignSHA256:  campaignSHA,
		CodeFingerprint: c.CodeVersion.Fingerprint,
	}
	return d, nil
}

// EffectiveHandlingState overlays human dispositions on the automatic state.
func EffectiveHandlingState(c *model.Campaign, dispositions []model.Disposition) string {
	if len(dispositions) > 0 {
		return dispositions[len(dispositions)-1].HandlingState
	}
	return c.Handling.State
}
