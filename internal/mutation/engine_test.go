package mutation

import (
	"errors"
	"testing"
	"time"

	"mutriage/domain"
	"mutriage/internal/mockassert"
)

func sampleMutant() domain.Mutant {
	return domain.Mutant{
		ID:       "m1",
		ChangeID: "c1",
		File:     domain.FileVersion{Path: "a.go", Version: "v1", SHA256: "h"},
		Line:     10,
		Kind:     "boundary",
		Original: ">",
		Mutated:  ">=",
	}
}

func TestRunUsesMockAndRecordsHistory(t *testing.T) {
	engine := New()
	if err := engine.Add(sampleMutant()); err != nil {
		t.Fatal(err)
	}
	src := mockassert.New(
		mockassert.Scenario{MutantID: "m1", TestVersion: "tv1", Results: []domain.TestResult{
			{TestID: "t1", Status: domain.StatusPass},
		}},
		mockassert.Scenario{MutantID: "m1", TestVersion: "tv2", Results: []domain.TestResult{
			{TestID: "t1", Status: domain.StatusFail, Message: "boom"},
		}},
	)

	run1 := domain.Run{Number: 1, TestVersion: "tv1", StartedAt: time.Now()}
	first, err := engine.Run("m1", run1, src)
	if err != nil {
		t.Fatal(err)
	}
	if first.Verdict != domain.MutantSurvived {
		t.Fatalf("first verdict = %s, want survived", first.Verdict)
	}

	run2 := domain.Run{Number: 2, TestVersion: "tv2", StartedAt: time.Now()}
	second, err := engine.Run("m1", run2, src)
	if err != nil {
		t.Fatal(err)
	}
	if second.Verdict != domain.MutantKilled {
		t.Fatalf("second verdict = %s, want killed", second.Verdict)
	}

	history, err := engine.History("m1")
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 2 || history[0].Run.Number != 1 || history[1].Run.Number != 2 {
		t.Fatalf("history not preserved in order: %+v", history)
	}

	latest, ok, err := engine.Latest("m1")
	if err != nil || !ok || latest.Verdict != domain.MutantKilled {
		t.Fatalf("latest = %+v ok=%v err=%v", latest, ok, err)
	}
}

func TestRunMissingMockDataErrors(t *testing.T) {
	engine := New()
	_ = engine.Add(sampleMutant())
	src := mockassert.New()
	_, err := engine.Run("m1", domain.Run{Number: 1, TestVersion: "tv"}, src)
	if !errors.Is(err, mockassert.ErrNoMockData) {
		t.Fatalf("err = %v, want ErrNoMockData", err)
	}
}

func TestAddDuplicateAndGetMissing(t *testing.T) {
	engine := New()
	_ = engine.Add(sampleMutant())
	if err := engine.Add(sampleMutant()); !errors.Is(err, ErrDuplicateID) {
		t.Fatalf("duplicate err = %v, want ErrDuplicateID", err)
	}
	if _, err := engine.Get("nope"); !errors.Is(err, ErrMutantNotFound) {
		t.Fatalf("missing err = %v, want ErrMutantNotFound", err)
	}
}
