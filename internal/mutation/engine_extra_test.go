package mutation

import (
	"testing"

	"mutriage/domain"
	"mutriage/internal/mockassert"
)

func TestListByChangeAndAllLatest(t *testing.T) {
	engine := New()
	fv := domain.FileVersion{Path: "a.go", Version: "v1", SHA256: "h"}
	mutants := []domain.Mutant{
		{ID: "m-a", ChangeID: "c1", File: fv, Line: 1},
		{ID: "m-b", ChangeID: "c1", File: fv, Line: 2},
		{ID: "m-c", ChangeID: "c2", File: fv, Line: 3},
	}
	for _, m := range mutants {
		if err := engine.Add(m); err != nil {
			t.Fatal(err)
		}
	}

	if got := engine.ListByChange("c1"); len(got) != 2 || got[0].ID != "m-a" {
		t.Fatalf("ListByChange = %+v, want m-a,m-b", got)
	}

	src := mockassert.New(
		mockassert.Scenario{MutantID: "m-a", TestVersion: "tv1", Results: []domain.TestResult{
			{Status: domain.StatusPass},
		}},
		mockassert.Scenario{MutantID: "m-a", TestVersion: "tv2", Results: []domain.TestResult{
			{Status: domain.StatusFail},
		}},
	)
	run1 := domain.Run{Number: 1, TestVersion: "tv1"}
	run2 := domain.Run{Number: 2, TestVersion: "tv2"}
	if _, err := engine.Run("m-a", run1, src); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Run("m-a", run2, src); err != nil {
		t.Fatal(err)
	}

	latest, ok, err := engine.Latest("m-a")
	if err != nil || !ok || latest.Verdict != domain.MutantKilled || latest.Run.Number != 2 {
		t.Fatalf("latest = %+v ok=%v err=%v", latest, ok, err)
	}
	notRun, ok, err := engine.Latest("m-b")
	if err != nil || ok || notRun.Verdict != "" {
		t.Fatalf("never-run latest = %+v ok=%v err=%v", notRun, ok, err)
	}

	all := engine.AllLatest()
	if len(all) != 1 || all[0].MutantID != "m-a" || all[0].Verdict != domain.MutantKilled {
		t.Fatalf("AllLatest = %+v, want only m-a latest", all)
	}
}

func TestRunAndHistoryMissingMutant(t *testing.T) {
	engine := New()
	src := mockassert.New()
	if _, err := engine.Run("ghost", domain.Run{Number: 1}, src); err == nil {
		t.Fatal("run missing mutant should error")
	}
	if _, err := engine.History("ghost"); err == nil {
		t.Fatal("history of missing mutant should error")
	}
	if _, _, err := engine.Latest("ghost"); err == nil {
		t.Fatal("latest of missing mutant should error")
	}
}
