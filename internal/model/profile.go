package model

import (
	"fmt"
	"time"
)

// Profile describes the local mock's instability envelope. Every attempt is
// generated from this profile plus a per-attempt seed.
type Profile struct {
	Seed              int64   `json:"seed"`
	RandomFailureRate float64 `json:"random_failure_rate"`
	DelayMinMS        int     `json:"delay_min_ms"`
	DelayMaxMS        int     `json:"delay_max_ms"`
	DeadlineMS        int     `json:"deadline_ms"`
	LockHoldMinMS     int     `json:"lock_hold_min_ms"`
	LockHoldMaxMS     int     `json:"lock_hold_max_ms"`
	LockBudgetMS      int     `json:"lock_budget_ms"`
	SleepEnabled      bool    `json:"sleep_enabled"`
}

// DefaultProfile exposes all three fluctuation axes at near-threshold margins.
func DefaultProfile() Profile {
	return Profile{
		Seed:              20261207,
		RandomFailureRate: 0.25,
		DelayMinMS:        1,
		DelayMaxMS:        11,
		DeadlineMS:        8,
		LockHoldMinMS:     0,
		LockHoldMaxMS:     10,
		LockBudgetMS:      10,
		SleepEnabled:      true,
	}
}

// Validate rejects profiles that could never be meaningfully interpreted.
func (p Profile) Validate() error {
	if p.RandomFailureRate < 0 || p.RandomFailureRate > 1 {
		return fmt.Errorf("random_failure_rate must be within [0,1]: %v", p.RandomFailureRate)
	}
	if p.DelayMinMS < 0 || p.DelayMaxMS < p.DelayMinMS {
		return fmt.Errorf("invalid delay range: %d..%d", p.DelayMinMS, p.DelayMaxMS)
	}
	if p.LockHoldMinMS < 0 || p.LockHoldMaxMS < p.LockHoldMinMS {
		return fmt.Errorf("invalid lock hold range: %d..%d", p.LockHoldMinMS, p.LockHoldMaxMS)
	}
	if p.DeadlineMS <= 0 {
		return fmt.Errorf("deadline_ms must be positive: %d", p.DeadlineMS)
	}
	if p.LockBudgetMS <= 0 {
		return fmt.Errorf("lock_budget_ms must be positive: %d", p.LockBudgetMS)
	}
	return nil
}

// Clone returns a deep-enough copy for safe reuse across campaigns.
func (p Profile) Clone() Profile {
	return p
}

// Deadline returns the profile deadline as a duration.
func (p Profile) Deadline() time.Duration {
	return time.Duration(p.DeadlineMS) * time.Millisecond
}

// LockBudget returns the lock acquisition budget as a duration.
func (p Profile) LockBudget() time.Duration {
	return time.Duration(p.LockBudgetMS) * time.Millisecond
}

// Description is used in evidence messages without leaking unstable formatting.
func (p Profile) Description() string {
	return fmt.Sprintf("seed=%d rate=%.2f delay=%d..%dms deadline=%dms lock=%d..%dms/%dms",
		p.Seed, p.RandomFailureRate, p.DelayMinMS, p.DelayMaxMS, p.DeadlineMS,
		p.LockHoldMinMS, p.LockHoldMaxMS, p.LockBudgetMS)
}
