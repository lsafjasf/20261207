package probe

import (
	"testing"
	"time"

	"flaky-evidence/internal/model"
	"flaky-evidence/internal/resource"
)

func fakeClock(base time.Time, step time.Duration) func() time.Time {
	n := 0
	return func() time.Time {
		n++
		return base.Add(time.Duration(n) * step)
	}
}

func TestDeriveSeedIsStableAndVaries(t *testing.T) {
	first := DeriveSeed(20261207, 1)
	second := DeriveSeed(20261207, 1)
	if first != second {
		t.Fatalf("seed derivation is not stable: %d != %d", first, second)
	}
	if DeriveSeed(20261207, 2) == first {
		t.Fatal("different attempts should derive different seeds")
	}
	if DeriveSeed(1001, 1) == first {
		t.Fatal("different campaigns should derive different seeds")
	}
}

func TestExecuteRecordsPassAndRandomFailure(t *testing.T) {
	base := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	profile := model.Profile{
		Seed: 20261207, RandomFailureRate: 0,
		DelayMinMS: 0, DelayMaxMS: 0,
		DeadlineMS:    1000,
		LockHoldMinMS: 0, LockHoldMaxMS: 0, LockBudgetMS: 1000,
	}
	att := Execute(profile.Seed, 1, profile, Options{
		Now:  fakeClock(base, time.Millisecond),
		Lock: resource.New(LockPool),
	})
	if !att.Passed || len(att.Causes) != 0 {
		t.Fatalf("expected a pass, got passed=%t causes=%v message=%s", att.Passed, att.Causes, att.Message)
	}
	if att.Input.RawSample.RandomFail {
		t.Fatal("rate 0 attempt reported a random failure")
	}

	profile.RandomFailureRate = 1
	att = Execute(profile.Seed, 1, profile, Options{
		Now:  fakeClock(base, time.Millisecond),
		Lock: resource.New(LockPool),
	})
	if att.Passed || len(att.Causes) != 1 || att.Causes[0] != model.CauseRandomData {
		t.Fatalf("expected random_data failure, got passed=%t causes=%v", att.Passed, att.Causes)
	}
}

func TestExecuteRecordsTimingFailure(t *testing.T) {
	base := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	profile := model.Profile{
		Seed: 1, RandomFailureRate: 0,
		DelayMinMS: 0, DelayMaxMS: 0, DeadlineMS: 2,
		LockHoldMinMS: 0, LockHoldMaxMS: 0, LockBudgetMS: 1000,
	}
	att := Execute(profile.Seed, 1, profile, Options{
		Now:  fakeClock(base, 5*time.Millisecond),
		Lock: resource.New(LockPool),
	})
	if att.Passed || len(att.Causes) != 1 || att.Causes[0] != model.CauseTiming {
		t.Fatalf("expected timing failure, got passed=%t causes=%v message=%s", att.Passed, att.Causes, att.Message)
	}
	if att.Clock.ObservedMS <= 2 {
		t.Fatalf("expected observed time above deadline, got %v", att.Clock.ObservedMS)
	}
}

func TestExecuteIsDeterministicForSameSeed(t *testing.T) {
	base := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	profile := model.DefaultProfile()
	profile.SleepEnabled = false
	profile.RandomFailureRate = 0
	profile.DeadlineMS = 1000
	profile.LockBudgetMS = 1000
	profile.LockHoldMinMS = 0
	profile.LockHoldMaxMS = 2
	first := Execute(profile.Seed, 1, profile, Options{Now: fakeClock(base, time.Millisecond), Lock: resource.New(LockPool)})
	second := Execute(profile.Seed, 1, profile, Options{Now: fakeClock(base, time.Millisecond), Lock: resource.New(LockPool)})
	if first.Input.RawSample.RandomValue != second.Input.RawSample.RandomValue ||
		first.Input.RawSample.DelayMS != second.Input.RawSample.DelayMS ||
		first.Input.RawSample.LockHoldMS != second.Input.RawSample.LockHoldMS {
		t.Fatalf("seeded samples differ: %+v vs %+v", first.Input.RawSample, second.Input.RawSample)
	}
}
