package mock

import (
	"testing"
	"time"

	"flaky-evidence/internal/model"
)

func TestRegressionSamplesAreReproduced(t *testing.T) {
	catalog, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if err := catalog.VerifyRegression(); err != nil {
		t.Fatal(err)
	}
	if len(catalog.Scenarios) != 3 {
		t.Fatalf("expected 3 demo scenarios, got %d", len(catalog.Scenarios))
	}
}

func TestSampleIsDeterministicAndRespectsRate(t *testing.T) {
	at := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	first := Sample(42, model.DefaultProfile(), at)
	second := Sample(42, model.DefaultProfile(), at)
	if first != second {
		t.Fatalf("sample is not deterministic: %+v != %+v", first, second)
	}
	p := model.DefaultProfile()
	p.RandomFailureRate = 0
	for seed := int64(1); seed <= 20; seed++ {
		if Sample(seed, p, at).RandomFail {
			t.Fatalf("rate 0 produced a random failure at seed %d", seed)
		}
	}
	p.RandomFailureRate = 1
	for seed := int64(1); seed <= 20; seed++ {
		if !Sample(seed, p, at).RandomFail {
			t.Fatalf("rate 1 did not produce a random failure at seed %d", seed)
		}
	}
}

func TestCatalogScenarios(t *testing.T) {
	catalog, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"flaky-three-axes", "stable-pass", "stable-random-fail"} {
		sc, ok := catalog.Scenario(name)
		if !ok {
			t.Fatalf("missing scenario %q", name)
		}
		if err := sc.Profile.Validate(); err != nil {
			t.Fatalf("scenario %s has invalid profile: %v", name, err)
		}
	}
}
