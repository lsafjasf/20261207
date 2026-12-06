package domain

import "testing"

func TestVerdictFromResults(t *testing.T) {
	cases := []struct {
		name    string
		results []TestResult
		want    MutantStatus
	}{
		{"empty", nil, MutantNotRun},
		{"all pass means survived", []TestResult{
			{Status: StatusPass}, {Status: StatusPass},
		}, MutantSurvived},
		{"any real fail kills", []TestResult{
			{Status: StatusPass}, {Status: StatusFail},
		}, MutantKilled},
		{"timeout alone is not a kill", []TestResult{
			{Status: StatusTimeout},
		}, MutantTimeoutOnly},
		{"timeout with passes still not a kill", []TestResult{
			{Status: StatusPass}, {Status: StatusTimeout},
		}, MutantTimeoutOnly},
		{"fail wins even when timeout present", []TestResult{
			{Status: StatusTimeout}, {Status: StatusFail},
		}, MutantKilled},
		{"unknown only treated as not run", []TestResult{
			{Status: TestStatus("weird")},
		}, MutantNotRun},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := VerdictFromResults(tc.results); got != tc.want {
				t.Fatalf("verdict = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestTestStatusValid(t *testing.T) {
	for _, s := range []TestStatus{StatusPass, StatusFail, StatusTimeout} {
		if !s.Valid() {
			t.Errorf("status %s should be valid", s)
		}
	}
	if TestStatus("bogus").Valid() {
		t.Error("bogus status should be invalid")
	}
}

func TestWeaknessScore(t *testing.T) {
	// 全部存活且零覆盖：存活率 1 权重 0.7 + 覆盖缺口 1 权重 0.3 = 1。
	if got := WeaknessScore(4, 3, 1, 0); got != 1.0 {
		t.Fatalf("score = %v, want 1", got)
	}
	// 全部杀死且全覆盖：评分为 0。
	if got := WeaknessScore(4, 0, 0, 1); got != 0.0 {
		t.Fatalf("score = %v, want 0", got)
	}
	// 无变异体时只反映覆盖缺口。
	if got := WeaknessScore(0, 0, 0, 0.4); got != 0.6 {
		t.Fatalf("score = %v, want 0.6", got)
	}
	// 覆盖率超出 [0,1] 会被钳制。
	if got := WeaknessScore(0, 0, 0, 2); got != 0.0 {
		t.Fatalf("score = %v, want 0", got)
	}
}

func TestCountByVerdict(t *testing.T) {
	results := []MutationResult{
		{Verdict: MutantKilled},
		{Verdict: MutantSurvived},
		{Verdict: MutantSurvived},
		{Verdict: MutantTimeoutOnly},
		{Verdict: MutantNotRun},
	}
	killed, survived, timeoutOnly, notRun := CountByVerdict(results)
	if killed != 1 || survived != 2 || timeoutOnly != 1 || notRun != 1 {
		t.Fatalf("counts = (%d,%d,%d,%d), want (1,2,1,1)",
			killed, survived, timeoutOnly, notRun)
	}
}
