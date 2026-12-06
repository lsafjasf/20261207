package engine

import "flaky-evidence/internal/model"

// BuildFluctuation compares inputs, observed clocks and lock waits across all
// attempts in one bound campaign.
func BuildFluctuation(attempts []model.Attempt, p model.Profile, fingerprint string) model.Fluctuation {
	f := model.Fluctuation{
		Count:       len(attempts),
		CauseCounts: map[string]int{},
		RandomValue: statOf(nil),
		ObservedMS:  statOf(nil),
		LockWaitMS:  statOf(nil),
	}
	var randomValues, observedValues, lockValues []float64
	for _, a := range attempts {
		if a.Passed {
			f.Passed++
		} else {
			f.Failed++
		}
		randomValues = append(randomValues, a.Input.RawSample.RandomValue)
		observedValues = append(observedValues, a.Clock.ObservedMS)
		lockValues = append(lockValues, a.Lock.AcquireWaitMS)
		for _, cause := range a.Causes {
			f.CauseCounts[cause]++
		}
	}
	if f.Count > 0 {
		f.PassRate = float64(f.Passed) / float64(f.Count)
	}
	f.RandomValue = statOf(randomValues)
	f.ObservedMS = statOf(observedValues)
	f.LockWaitMS = statOf(lockValues)
	f.Signals = buildSignals(f, p, fingerprint)
	return f
}

func statOf(values []float64) model.Stat {
	s := model.Stat{Values: append([]float64(nil), values...)}
	if len(values) == 0 {
		s.Values = []float64{}
		return s
	}
	s.Min, s.Max = values[0], values[0]
	sum := 0.0
	for _, v := range values {
		if v < s.Min {
			s.Min = v
		}
		if v > s.Max {
			s.Max = v
		}
		sum += v
	}
	s.Avg = sum / float64(len(values))
	return s
}
