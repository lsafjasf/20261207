package weakarea

import (
	"testing"
	"time"

	"mutriage/domain"
	"mutriage/internal/changes"
	"mutriage/internal/coverage"
	"mutriage/internal/mockassert"
	"mutriage/internal/mutation"
)

// TestHighCoverageStillFlaggedWhenMutantsSurvive 验证核心论点：
// 即使覆盖率 100%，存活/仅超时变异仍会把文件标为薄弱。
func TestHighCoverageStillFlaggedWhenMutantsSurvive(t *testing.T) {
	fv := domain.FileVersion{Path: "a.go", Version: "v1", SHA256: "h"}
	changeStore := changes.New()
	if err := changeStore.Add(domain.Change{
		ID: "c1", File: fv, Lines: []domain.LineRange{{Start: 1, End: 2}},
	}); err != nil {
		t.Fatal(err)
	}

	engine := mutation.New()
	mutants := []domain.Mutant{
		{ID: "m1", ChangeID: "c1", File: fv, Line: 1, Kind: "k"},
		{ID: "m2", ChangeID: "c1", File: fv, Line: 2, Kind: "k"},
	}
	for _, m := range mutants {
		if err := engine.Add(m); err != nil {
			t.Fatal(err)
		}
	}

	src := mockassert.New(
		mockassert.Scenario{MutantID: "m1", TestVersion: "tv", Results: []domain.TestResult{
			{Status: domain.StatusPass},
		}},
		mockassert.Scenario{MutantID: "m2", TestVersion: "tv", Results: []domain.TestResult{
			{Status: domain.StatusPass}, {Status: domain.StatusTimeout},
		}},
	)
	run := domain.Run{Number: 1, TestVersion: "tv"}
	for _, m := range mutants {
		if _, err := engine.Run(m.ID, run, src); err != nil {
			t.Fatal(err)
		}
	}

	covStore := coverage.New()
	// 变更行 1、2 全部覆盖：覆盖率 100%。
	covStore.Add(fv, run, []int{1, 2}, []int{1, 2}, time.Now())

	report := Analyze(changeStore, engine, covStore, time.Now())
	if len(report.Areas) != 1 {
		t.Fatalf("areas = %d, want 1", len(report.Areas))
	}
	area := report.Areas[0]
	if area.CoveragePct != 1.0 {
		t.Fatalf("coverage = %v, want 1.0", area.CoveragePct)
	}
	if area.Survived != 1 || area.TimeoutOnly != 1 || area.Killed != 0 {
		t.Fatalf("counts = %+v", area)
	}
	// 覆盖率缺口为 0，但存活率 100%，评分应为 0.7 而不是 0。
	if area.WeaknessScore != 0.7 {
		t.Fatalf("weakness = %v, want 0.7", area.WeaknessScore)
	}
	if len(area.UncoveredRanges) != 0 {
		t.Fatalf("fully covered file should have no uncovered ranges: %+v", area.UncoveredRanges)
	}
}

func TestAreasOrderedByWeaknessDescending(t *testing.T) {
	weak := domain.FileVersion{Path: "weak.go", Version: "v1", SHA256: "1"}
	strong := domain.FileVersion{Path: "strong.go", Version: "v1", SHA256: "2"}

	changeStore := changes.New()
	_ = changeStore.Add(domain.Change{ID: "cw", File: weak, Lines: []domain.LineRange{{Start: 1, End: 1}}})
	_ = changeStore.Add(domain.Change{ID: "cs", File: strong, Lines: []domain.LineRange{{Start: 1, End: 1}}})

	engine := mutation.New()
	_ = engine.Add(domain.Mutant{ID: "mw", ChangeID: "cw", File: weak, Line: 1})
	_ = engine.Add(domain.Mutant{ID: "ms", ChangeID: "cs", File: strong, Line: 1})

	src := mockassert.New(
		mockassert.Scenario{MutantID: "mw", TestVersion: "tv", Results: []domain.TestResult{
			{Status: domain.StatusPass},
		}},
		mockassert.Scenario{MutantID: "ms", TestVersion: "tv", Results: []domain.TestResult{
			{Status: domain.StatusFail},
		}},
	)
	run := domain.Run{Number: 1, TestVersion: "tv"}
	_, _ = engine.Run("mw", run, src)
	_, _ = engine.Run("ms", run, src)

	covStore := coverage.New()
	covStore.Add(weak, run, nil, []int{1}, time.Now())
	covStore.Add(strong, run, []int{1}, []int{1}, time.Now())

	report := Analyze(changeStore, engine, covStore, time.Now())
	if report.Areas[0].File.Path != "weak.go" {
		t.Fatalf("weakest first = %s, want weak.go", report.Areas[0].File.Path)
	}
	if report.Areas[1].WeaknessScore >= report.Areas[0].WeaknessScore {
		t.Fatalf("ordering wrong: %+v", report.Areas)
	}
}
