package mockassert

import (
	"errors"
	"testing"

	"mutriage/domain"
)

func TestRunMutantReturnsCopyAndSeparatesTimeout(t *testing.T) {
	src := New(Scenario{
		MutantID:    "m1",
		TestVersion: "tv1",
		Results: []domain.TestResult{
			{TestID: "t1", Status: domain.StatusPass},
			{TestID: "t2", Status: domain.StatusTimeout},
		},
	})

	if !src.HasScenario("m1", "tv1") {
		t.Fatal("expected scenario to exist")
	}
	results, err := src.RunMutant("m1", "tv1")
	if err != nil {
		t.Fatal(err)
	}
	if results[1].Status != domain.StatusTimeout {
		t.Fatalf("timeout status not preserved: %+v", results[1])
	}

	// 修改返回的切片不得污染 mock 内部数据。
	results[0].Status = domain.StatusFail
	again, _ := src.RunMutant("m1", "tv1")
	if again[0].Status != domain.StatusPass {
		t.Fatalf("mock internal state mutated: %+v", again[0])
	}

	if _, err := src.RunMutant("missing", "tv1"); !errors.Is(err, ErrNoMockData) {
		t.Fatalf("missing scenario err = %v, want ErrNoMockData", err)
	}
}
