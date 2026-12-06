package model

import (
	"fmt"
	"time"
)

// Failure causes are deliberately narrow so evidence stays comparable across
// runs: random input, wall-clock timing, and shared-resource locking.
const (
	CauseRandomData     = "random_data"
	CauseTiming         = "timing"
	CauseLockContention = "lock_contention"
)

type ClockEvidence struct {
	WallStart      time.Time `json:"wall_start"`
	WallEnd        time.Time `json:"wall_end"`
	ObservedMS     float64   `json:"observed_ms"`
	PlannedDelayMS int       `json:"planned_delay_ms"`
	DriftMS        float64   `json:"drift_ms"`
	ClockSource    string    `json:"clock_source"`
}

type LockEvidence struct {
	Pool            string    `json:"pool"`
	ContenderHoldMS int       `json:"contender_hold_ms"`
	AcquireBudgetMS int       `json:"acquire_budget_ms"`
	AcquireWaitMS   float64   `json:"acquire_wait_ms"`
	Acquired        bool      `json:"acquired"`
	Contention      bool      `json:"contention"`
	ContenderStart  time.Time `json:"contender_start"`
	AcquiredAt      time.Time `json:"acquired_at"`
}

// ProbeRequest fully describes one seeded attempt. It is small enough to
// replay without relying on hidden mutable state.
type ProbeRequest struct {
	Attempt      int     `json:"attempt"`
	CampaignSeed int64   `json:"campaign_seed"`
	Profile      Profile `json:"profile"`
}

// MockSample is the unstable local sample that drives an attempt.
type MockSample struct {
	Attempt     int       `json:"attempt"`
	Seed        int64     `json:"seed"`
	RandomValue float64   `json:"random_value"`
	RandomFail  bool      `json:"random_fail"`
	DelayMS     int       `json:"delay_ms"`
	LockHoldMS  int       `json:"lock_hold_ms"`
	MockVersion string    `json:"mock_version"`
	GeneratedAt time.Time `json:"generated_at"`
}

type AttemptInput struct {
	AttemptIndex int          `json:"attempt_index"`
	CampaignSeed int64        `json:"campaign_seed"`
	Seed         int64        `json:"seed"`
	Request      ProbeRequest `json:"request"`
	RawSample    MockSample   `json:"raw_sample"`
}

// Reproduction is a minimal, seed-addressed recipe for one failed attempt.
type Reproduction struct {
	Title         string   `json:"title"`
	Target        string   `json:"target"`
	Kind          string   `json:"kind"`
	Seed          int64    `json:"seed"`
	Profile       Profile  `json:"profile"`
	FailedCauses  []string `json:"failed_causes"`
	Steps         []string `json:"steps"`
	ReplayCommand string   `json:"replay_command"`
	Minimal       bool     `json:"minimal"`
	Notes         string   `json:"notes"`
}

type Attempt struct {
	Index      int           `json:"index"`
	ID         string        `json:"id"`
	StartedAt  time.Time     `json:"started_at"`
	FinishedAt time.Time     `json:"finished_at"`
	DurationMS float64       `json:"duration_ms"`
	Passed     bool          `json:"passed"`
	Causes     []string      `json:"causes"`
	Message    string        `json:"message"`
	Input      AttemptInput  `json:"input"`
	Clock      ClockEvidence `json:"clock"`
	Lock       LockEvidence  `json:"lock"`
	Repro      *Reproduction `json:"repro,omitempty"`
}

func AttemptID(index int) string { return fmt.Sprintf("attempt-%03d", index) }
