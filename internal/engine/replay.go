package engine

import (
	"fmt"
	"time"

	"flaky-evidence/internal/archive"
	"flaky-evidence/internal/model"
	"flaky-evidence/mock"
)

type ReplayResult struct {
	CampaignID         string           `json:"campaign_id"`
	AttemptIndex       int              `json:"attempt_index"`
	StoredSeed         int64            `json:"stored_seed"`
	Expected           model.MockSample `json:"expected"`
	Actual             model.MockSample `json:"actual"`
	DeterministicMatch bool             `json:"deterministic_match"`
	Stale              bool             `json:"stale"`
	Freshness          model.Freshness  `json:"freshness"`
	ReplayedAt         time.Time        `json:"replayed_at"`
	OK                 bool             `json:"ok"`
	Message            string           `json:"message"`
}

// Replay regenerates the deterministic random sample from the archived seed.
// Timing and lock values are intentionally not required to be identical.
func Replay(root, campaignID string, attemptIndex int, current model.CodeVersion) (*ReplayResult, error) {
	c, err := archive.LoadCampaign(root, campaignID)
	if err != nil {
		return nil, fmt.Errorf("load campaign: %w", err)
	}
	att, err := archive.LoadAttempt(root, campaignID, attemptIndex)
	if err != nil {
		return nil, fmt.Errorf("load attempt %d: %w", attemptIndex, err)
	}
	expected := att.Input.RawSample
	actual := mock.Sample(att.Input.Seed, att.Input.Request.Profile, time.Time{})
	actual.Attempt = attemptIndex
	actual.GeneratedAt = time.Now().UTC()
	match := expected.RandomValue == actual.RandomValue &&
		expected.RandomFail == actual.RandomFail &&
		expected.DelayMS == actual.DelayMS &&
		expected.LockHoldMS == actual.LockHoldMS &&
		expected.Seed == actual.Seed
	fresh := Freshness(c, current)
	res := &ReplayResult{
		CampaignID:         campaignID,
		AttemptIndex:       attemptIndex,
		StoredSeed:         att.Input.Seed,
		Expected:           expected,
		Actual:             actual,
		DeterministicMatch: match,
		Stale:              fresh.Stale,
		Freshness:          fresh,
		ReplayedAt:         time.Now().UTC(),
		OK:                 match && !fresh.Stale,
	}
	switch {
	case !match:
		res.Message = "deterministic sample mismatch: stored seed no longer reproduces the archived random/timing/lock sample"
	case fresh.Stale:
		res.Message = "sample reproduced, but the conclusion expired because " + fresh.Reason
	default:
		res.Message = "deterministic sample reproduced against the same code fingerprint"
	}
	return res, nil
}
