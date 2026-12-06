// Package mock supplies deterministic, locally generated unstable samples.
// It never talks to a remote service, so evidence can be replayed offline.
package mock

import (
	"embed"
	"encoding/json"
	"fmt"
	"math/rand"
	"time"

	"flaky-evidence/internal/model"
)

const Version = "local-mock-1.0"

//go:embed unstable_samples.json
var catalogFS embed.FS

type Scenario struct {
	Name    string        `json:"name"`
	Runs    int           `json:"runs"`
	Note    string        `json:"note"`
	Profile model.Profile `json:"profile"`
}

type RegressionSample struct {
	Seed        int64   `json:"seed"`
	RandomValue float64 `json:"random_value"`
	RandomFail  bool    `json:"random_fail"`
	DelayMS     int     `json:"delay_ms"`
	LockHoldMS  int     `json:"lock_hold_ms"`
}

type Catalog struct {
	Version           string             `json:"version"`
	Description       string             `json:"description"`
	Scenarios         []Scenario         `json:"scenarios"`
	RegressionSamples []RegressionSample `json:"regression_samples"`
}

// LoadCatalog returns the embedded local sample catalogue.
func LoadCatalog() (*Catalog, error) {
	raw, err := catalogFS.ReadFile("unstable_samples.json")
	if err != nil {
		return nil, fmt.Errorf("read embedded mock catalog: %w", err)
	}
	var c Catalog
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, fmt.Errorf("decode embedded mock catalog: %w", err)
	}
	if c.Version == "" {
		return nil, fmt.Errorf("mock catalog has no version")
	}
	return &c, nil
}

func (c *Catalog) Scenario(name string) (Scenario, bool) {
	for _, s := range c.Scenarios {
		if s.Name == name {
			return s, true
		}
	}
	return Scenario{}, false
}

// VerifyRegression proves the mock still reproduces archived sample values.
func (c *Catalog) VerifyRegression() error {
	for _, want := range c.RegressionSamples {
		got := Sample(want.Seed, model.DefaultProfile(), time.Time{})
		if got.RandomValue != want.RandomValue || got.RandomFail != want.RandomFail ||
			got.DelayMS != want.DelayMS || got.LockHoldMS != want.LockHoldMS {
			return fmt.Errorf("seed %d regression mismatch: got %+v want %+v", want.Seed, got, want)
		}
	}
	return nil
}

// Sample deterministically maps a seed to one unstable sample. The draw order
// is part of the contract: random value, delay, lock hold.
func Sample(seed int64, p model.Profile, at time.Time) model.MockSample {
	r := rand.New(rand.NewSource(seed))
	randomValue := r.Float64()
	delay := randomInRange(r, p.DelayMinMS, p.DelayMaxMS)
	lockHold := randomInRange(r, p.LockHoldMinMS, p.LockHoldMaxMS)
	return model.MockSample{
		Seed:        seed,
		RandomValue: randomValue,
		RandomFail:  randomValue < p.RandomFailureRate,
		DelayMS:     delay,
		LockHoldMS:  lockHold,
		MockVersion: Version,
		GeneratedAt: at,
	}
}

func randomInRange(r *rand.Rand, min, max int) int {
	if max <= min {
		return min
	}
	return min + r.Intn(max-min+1)
}
