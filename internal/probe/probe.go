// Package probe executes one seeded attempt against the local mock and records
// evidence for the random, clock and shared-lock axes.
package probe

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"flaky-evidence/internal/model"
	"flaky-evidence/internal/resource"
	"flaky-evidence/mock"
)

const LockPool = "shared-resource-lock"

type Options struct {
	Now           func() time.Time
	Lock          *resource.Lock
	Target        string
	ReplayCommand func(attempt int) string
}

func Execute(campaignSeed int64, attempt int, p model.Profile, opts Options) model.Attempt {
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	lock := opts.Lock
	if lock == nil {
		lock = resource.New(LockPool)
	}
	target := opts.Target
	if target == "" {
		target = "mock.unstable_sample_check"
	}

	startedAt := now().UTC()
	seed := DeriveSeed(campaignSeed, attempt)
	sample := mock.Sample(seed, p, now().UTC())
	sample.Attempt = attempt

	clockStart := now().UTC()
	if p.SleepEnabled && sample.DelayMS > 0 {
		time.Sleep(time.Duration(sample.DelayMS) * time.Millisecond)
	}
	clockEnd := now().UTC()
	observed := round3(clockEnd.Sub(clockStart))

	contenderStart := now().UTC()
	contenderReady := make(chan struct{})
	go func() {
		lock.Acquire(context.Background())
		close(contenderReady)
		if sample.LockHoldMS > 0 {
			time.Sleep(time.Duration(sample.LockHoldMS) * time.Millisecond)
		}
		lock.Release()
	}()
	<-contenderReady
	wait, acquired, acquiredAt := lock.TryAcquire(p.LockBudget())
	if acquired {
		lock.Release()
		acquiredAt = acquiredAt.UTC()
	}

	causes := evaluate(p, sample, observed, acquired)
	passed := len(causes) == 0
	status := "pass"
	if !passed {
		status = "fail"
	}
	message := fmt.Sprintf("%s: random=%.4f rate=%.2f delay=%dms observed=%.2fms deadline=%dms lock_wait=%.2fms budget=%dms acquired=%t",
		status, sample.RandomValue, p.RandomFailureRate, sample.DelayMS, observed,
		p.DeadlineMS, round3(wait), p.LockBudgetMS, acquired)
	finishedAt := now().UTC()

	att := model.Attempt{
		Index:      attempt,
		ID:         fmt.Sprintf("attempt-%03d", attempt),
		StartedAt:  startedAt,
		FinishedAt: finishedAt,
		DurationMS: round3(finishedAt.Sub(startedAt)),
		Passed:     passed,
		Causes:     causes,
		Message:    message,
		Input: model.AttemptInput{
			AttemptIndex: attempt,
			CampaignSeed: campaignSeed,
			Seed:         seed,
			Request: model.ProbeRequest{
				Attempt:      attempt,
				CampaignSeed: campaignSeed,
				Profile:      p.Clone(),
			},
			RawSample: sample,
		},
		Clock: model.ClockEvidence{
			WallStart:      clockStart,
			WallEnd:        clockEnd,
			ObservedMS:     observed,
			PlannedDelayMS: sample.DelayMS,
			DriftMS:        roundFloat(observed - float64(sample.DelayMS)),
			ClockSource:    "monotonic+wall",
		},
		Lock: model.LockEvidence{
			Pool:            lock.Name(),
			ContenderHoldMS: sample.LockHoldMS,
			AcquireBudgetMS: p.LockBudgetMS,
			AcquireWaitMS:   round3(wait),
			Acquired:        acquired,
			Contention:      true,
			ContenderStart:  contenderStart,
			AcquiredAt:      acquiredAt,
		},
	}
	if !passed && opts.ReplayCommand != nil {
		att.Repro = BuildRepro(att, target, opts.ReplayCommand(attempt))
	}
	return att
}

func evaluate(p model.Profile, s model.MockSample, observed float64, acquired bool) []string {
	causes := make([]string, 0, 3)
	if s.RandomFail {
		causes = append(causes, model.CauseRandomData)
	}
	if observed > float64(p.DeadlineMS) {
		causes = append(causes, model.CauseTiming)
	}
	if !acquired {
		causes = append(causes, model.CauseLockContention)
	}
	return causes
}

func round3(d time.Duration) float64 {
	ms := float64(d) / float64(time.Millisecond)
	return math.Round(ms*1000) / 1000
}

func roundFloat(v float64) float64 {
	return math.Round(v*1000) / 1000
}

func CausesLabel(causes []string) string {
	if len(causes) == 0 {
		return "none"
	}
	return strings.Join(causes, ", ")
}
