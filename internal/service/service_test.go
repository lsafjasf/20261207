package service_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	prefexplain "prefexplain"
	"prefexplain/internal/domain"
	"prefexplain/internal/service"
)

func newTestService(t *testing.T) (*service.Service, string) {
	t.Helper()
	root := t.TempDir()
	svc := service.New(root)
	frozen := time.Date(2026, 12, 6, 17, 32, 18, 280046749, time.UTC)
	svc.SetClock(func() time.Time { return frozen })
	svc.SetRunID("run-test-0032")
	if err := svc.LoadMock(prefexplain.MockRankerJSON); err != nil {
		t.Fatalf("load mock: %v", err)
	}
	return svc, root
}

func itemByID(t *testing.T, result *domain.Result, id string) domain.RankedItem {
	t.Helper()
	for _, item := range result.Items {
		if item.Candidate.ID == id {
			return item
		}
	}
	t.Fatalf("candidate %s not found", id)
	return domain.RankedItem{}
}

func equalStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestSeedRowsAndMemoryVersions(t *testing.T) {
	svc, _ := newTestService(t)
	if got := svc.PreferenceCount(); got != 6 {
		t.Fatalf("preference rows = %d, want 6", got)
	}
	versions := svc.MemoryVersions("t-demo")
	want := map[string]int{
		"pref-budget": 1, "pref-coffee": 1, "pref-health": 1, "pref-hike": 1,
	}
	if len(versions) != len(want) {
		t.Fatalf("t-demo versions = %v, want %v", versions, want)
	}
	for id, v := range want {
		if versions[id] != v {
			t.Fatalf("version[%s]=%d, want %d", id, versions[id], v)
		}
	}
	if trail := svc.Trail("t-demo"); len(trail) != 1 || trail[0].Revision != 1 {
		t.Fatalf("initial trail = %+v, want single revision 1", trail)
	}
	if prefs := svc.Preferences("t-b"); len(prefs) != 2 {
		t.Fatalf("tenant B preferences = %d, want 2", len(prefs))
	}
}

func TestInitialRankingMatchesGoldenTranscript(t *testing.T) {
	svc, _ := newTestService(t)
	result, err := svc.Results("t-demo")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != 12 {
		t.Fatalf("items = %d, want 12", len(result.Items))
	}

	checks := []struct {
		id             string
		rank           int
		score          string
		base           float64
		baseline       int
		delta          int
		tags           []string
		factorIDs      []string
		factorContribs []string
		redacted       []bool
	}{
		{"cand-lakeside-walk", 1, "1.1333", 0.55, 9, 8,
			[]string{"rank_jump", "score_boost"},
			[]string{"pref-hike", "pref-health"}, []string{"+0.3333", "+0.2500"}, []bool{false, true}},
		{"cand-ridge-hike", 2, "1.1200", 0.62, 5, 3,
			[]string{"rank_jump", "score_boost"},
			[]string{"pref-hike"}, []string{"+0.5000"}, []bool{false}},
		{"cand-coffee-shop", 3, "1.0500", 0.70, 2, -1,
			nil, []string{"pref-coffee"}, []string{"+0.3500"}, []bool{false}},
		{"cand-yoga-studio", 4, "0.8300", 0.58, 8, 4,
			[]string{"rank_jump"},
			[]string{"pref-health"}, []string{"+0.2500"}, []bool{true}},
		{"cand-budget-market", 5, "0.8000", 0.50, 10, 5,
			[]string{"rank_jump"},
			[]string{"pref-budget"}, []string{"+0.3000"}, []bool{false}},
		{"cand-cinema", 6, "0.7200", 0.72, 1, -5,
			nil, nil, nil, nil},
	}
	for _, check := range checks {
		item := itemByID(t, result, check.id)
		if item.Rank != check.rank {
			t.Errorf("%s rank = %d, want %d", check.id, item.Rank, check.rank)
		}
		if got := fmt.Sprintf("%.4f", item.Score); got != check.score {
			t.Errorf("%s score = %s, want %s", check.id, got, check.score)
		}
		if item.BaseScore != check.base {
			t.Errorf("%s base = %v, want %v", check.id, item.BaseScore, check.base)
		}
		if item.BaselineRank != check.baseline || item.Delta != check.delta {
			t.Errorf("%s baseline/delta = #%d/%+d, want #%d/%+d",
				check.id, item.BaselineRank, item.Delta, check.baseline, check.delta)
		}
		if !equalStrings(item.AnomalyTags, check.tags) {
			t.Errorf("%s tags = %v, want %v", check.id, item.AnomalyTags, check.tags)
		}
		if len(item.Explanations) != len(check.factorIDs) {
			t.Fatalf("%s explanations = %d, want %d", check.id, len(item.Explanations), len(check.factorIDs))
		}
		for i, factor := range item.Explanations {
			if factor.PreferenceID != check.factorIDs[i] {
				t.Errorf("%s factor[%d] = %s, want %s", check.id, i, factor.PreferenceID, check.factorIDs[i])
			}
			if got := fmt.Sprintf("%+.4f", factor.Contrib); got != check.factorContribs[i] {
				t.Errorf("%s factor[%d] contrib = %s, want %s", check.id, i, got, check.factorContribs[i])
			}
			if factor.Redacted != check.redacted[i] {
				t.Errorf("%s factor[%d] redacted = %v, want %v", check.id, i, factor.Redacted, check.redacted[i])
			}
			if factor.PreferenceVersion != 1 {
				t.Errorf("%s factor[%d] version = %d, want 1", check.id, i, factor.PreferenceVersion)
			}
		}
	}

	if result.Anomalies.Count != 4 {
		t.Fatalf("anomaly count = %d, want 4", result.Anomalies.Count)
	}
	gotOrder := make([]string, 0, result.Anomalies.Count)
	for _, anomaly := range result.Anomalies.Items {
		gotOrder = append(gotOrder, anomaly.CandidateID)
	}
	wantOrder := []string{
		"cand-lakeside-walk", "cand-ridge-hike", "cand-yoga-studio", "cand-budget-market",
	}
	if !equalStrings(gotOrder, wantOrder) {
		t.Fatalf("anomaly order = %v, want %v", gotOrder, wantOrder)
	}
}

func TestInitialResponseHasNoCrossTenantOrSecret(t *testing.T) {
	svc, _ := newTestService(t)
	result, err := svc.Results("t-demo")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(result)
	text := string(raw)
	for _, forbidden := range []string{
		"pref-b-art", "pref-b-secret", `"tenant_id":"t-b"`,
		"SECRET-TENANT-B-0032-BETA", "SECRET-HEALTH-0032-ALPHA", "敏感记忆原文",
	} {
		if strings.Contains(text, forbidden) {
			t.Errorf("initial t-demo response leaks %q", forbidden)
		}
	}
}
