package engine

import (
	"strings"
	"testing"
	"time"

	"flaky-evidence/internal/model"
)

func testVersion(fp string) model.CodeVersion {
	return model.CodeVersion{
		GitSHA:               "test",
		Fingerprint:          fp,
		FingerprintAlgorithm: "sha256-tree-v1",
		GoVersion:            "test",
		ModuleDir:            "/tmp/test",
		CapturedAt:           time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC),
	}
}

func testRunner(cv model.CodeVersion) *Runner {
	base := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	n := 0
	return NewRunnerWithCodeVersion(Options{
		ArchiveRoot: "/tmp/archive",
		Now: func() time.Time {
			n++
			return base.Add(time.Duration(n) * time.Millisecond)
		},
		IDFunc: func(prefix string, at time.Time) string { return prefix + "-test" },
	}, cv)
}

func quietProfile(runs int, rate float64) model.Profile {
	p := model.DefaultProfile()
	p.RandomFailureRate = rate
	p.DelayMinMS = 0
	p.DelayMaxMS = 0
	p.DeadlineMS = 1000
	p.LockHoldMinMS = 0
	p.LockHoldMaxMS = 0
	p.LockBudgetMS = 1000
	p.SleepEnabled = false
	return p
}

func TestVerdictsAndAutoPassRules(t *testing.T) {
	cv := testVersion(strings.Repeat("a", 64))
	cases := []struct {
		name       string
		rate       float64
		runs       int
		seed       int64
		want       string
		allowPass  bool
		wantReview bool
	}{
		{"stable pass", 0, 4, 1, "stable_pass", true, false},
		{"stable fail", 1, 4, 1, "stable_fail", false, false},
		{"flaky mixed", 0.25, 12, 20261207, "flaky", false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := quietProfile(tc.runs, tc.rate)
			p.Seed = tc.seed
			c, err := testRunner(cv).Run(model.CampaignRequest{Caller: "tester", Target: DefaultTarget, Runs: tc.runs, Profile: p})
			if err != nil {
				t.Fatal(err)
			}
			if c.Verdict != tc.want {
				t.Fatalf("verdict=%s want %s (attempts=%+v)", c.Verdict, tc.want, c.Attempts)
			}
			if c.AutoPass != tc.allowPass {
				t.Fatalf("auto_pass=%t want %t for %s", c.AutoPass, tc.allowPass, tc.want)
			}
			if c.RequiresManualReview != tc.wantReview {
				t.Fatalf("requires_manual_review=%t want %t", c.RequiresManualReview, tc.wantReview)
			}
			if c.CodeVersion.Fingerprint != cv.Fingerprint {
				t.Fatalf("campaign not bound to supplied fingerprint")
			}
			for _, a := range c.Attempts {
				if a.Input.CampaignSeed != p.Seed {
					t.Fatalf("attempt %d not bound to campaign seed", a.Index)
				}
			}
		})
	}
}

func TestFlakyIsNeverAutoPassedAfterDisposition(t *testing.T) {
	cv := testVersion(strings.Repeat("b", 64))
	p := quietProfile(12, 0.25)
	p.Seed = 20261207
	c, err := testRunner(cv).Run(model.CampaignRequest{Caller: "tester", Target: DefaultTarget, Runs: 12, Profile: p})
	if err != nil {
		t.Fatal(err)
	}
	if c.Verdict != "flaky" {
		t.Fatalf("expected a flaky campaign, got %s", c.Verdict)
	}
	d, err := RecordDisposition(c, DecisionConfirmedFlaky, "operator", "mixed axes", "sha", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if d.HandlingState != "disposition_recorded" || c.AutoPass {
		t.Fatalf("disposition must not auto-pass flaky evidence: state=%s auto_pass=%t", d.HandlingState, c.AutoPass)
	}
	if _, err := RecordDisposition(c, "auto_pass", "operator", "", "sha", time.Now()); err == nil {
		t.Fatal("auto_pass disposition must be rejected")
	}
}

func TestRepeatedRunsUseSameSeedAndCodeVersion(t *testing.T) {
	cv := testVersion(strings.Repeat("c", 64))
	p := quietProfile(6, 0.25)
	req := model.CampaignRequest{Caller: "tester", Target: DefaultTarget, Runs: 6, Profile: p}
	first, err := testRunner(cv).Run(req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := testRunner(cv).Run(req)
	if err != nil {
		t.Fatal(err)
	}
	for i := range first.Attempts {
		if first.Attempts[i].Input.Seed != second.Attempts[i].Input.Seed {
			t.Fatalf("attempt %d seed changed between repeated runs", i+1)
		}
		if first.Attempts[i].Input.RawSample.RandomValue != second.Attempts[i].Input.RawSample.RandomValue {
			t.Fatalf("attempt %d deterministic sample changed", i+1)
		}
	}
	if first.CodeVersion.Fingerprint != second.CodeVersion.Fingerprint {
		t.Fatal("repeated runs were not bound to the same code version")
	}
}

func TestFreshnessExpiresWhenFingerprintChanges(t *testing.T) {
	c := &model.Campaign{Verdict: "flaky", CodeVersion: testVersion(strings.Repeat("d", 64))}
	fresh := Freshness(c, testVersion(strings.Repeat("d", 64)))
	if fresh.Stale || fresh.EffectiveStatus != "flaky" {
		t.Fatalf("same fingerprint should stay fresh: %+v", fresh)
	}
	fresh = Freshness(c, testVersion(strings.Repeat("e", 64)))
	if !fresh.Stale || fresh.EffectiveStatus != "expired" {
		t.Fatalf("changed fingerprint should expire the verdict: %+v", fresh)
	}
}

func TestMinimalFailurePrefersMostCauses(t *testing.T) {
	c := &model.Campaign{Attempts: []model.Attempt{
		{Index: 1, Causes: []string{model.CauseRandomData}},
		{Index: 2, Causes: []string{model.CauseRandomData, model.CauseTiming}},
		{Index: 3, Passed: true},
	}}
	got := MinimalFailure(c)
	if got == nil || got.Index != 2 {
		t.Fatalf("expected attempt 2, got %+v", got)
	}
}
