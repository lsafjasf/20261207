package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"flaky-evidence/internal/archive"
	"flaky-evidence/internal/engine"
	"flaky-evidence/internal/model"
	"flaky-evidence/internal/server"
	"flaky-evidence/internal/version"
)

func buildFlakyCampaign(t *testing.T, root string) (*model.Campaign, model.CodeVersion) {
	t.Helper()
	cv := model.CodeVersion{
		Fingerprint:          strings.Repeat("a", 64),
		FingerprintAlgorithm: "sha256-tree-v1",
		ModuleDir:            "/tmp/module",
		CapturedAt:           time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC),
	}
	base := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	n := 0
	runner := engine.NewRunnerWithCodeVersion(engine.Options{
		ArchiveRoot: root,
		Now: func() time.Time {
			n++
			return base.Add(time.Duration(n) * time.Millisecond)
		},
		IDFunc: func(prefix string, at time.Time) string { return prefix + "-http-test" },
	}, cv)
	p := model.DefaultProfile()
	p.Seed = 20261207
	p.RandomFailureRate = 0.25
	p.DelayMinMS, p.DelayMaxMS = 0, 0
	p.DeadlineMS = 1000
	p.LockHoldMinMS, p.LockHoldMaxMS = 0, 0
	p.LockBudgetMS = 1000
	p.SleepEnabled = false
	c, err := runner.Run(model.CampaignRequest{Caller: "tester", Target: engine.DefaultTarget, Runs: 12, Profile: p})
	if err != nil {
		t.Fatal(err)
	}
	if c.Verdict != "flaky" {
		t.Fatalf("test fixture expected flaky, got %s", c.Verdict)
	}
	if _, err := archive.SaveCampaign(root, c); err != nil {
		t.Fatal(err)
	}
	return c, cv
}

func newTestServer(t *testing.T, root string, current model.CodeVersion, runner *engine.Runner) *httptest.Server {
	t.Helper()
	srv, err := server.New(server.Options{ArchiveRoot: root, CurrentVersion: &current, Runner: runner})
	if err != nil {
		t.Fatal(err)
	}
	return httptest.NewServer(srv.Handler())
}

func getJSON(t *testing.T, ts *httptest.Server, path string, out any) int {
	t.Helper()
	resp, err := http.Get(ts.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
	}
	return resp.StatusCode
}

func TestCampaignResponseCarriesFluctuationAndRunEvidence(t *testing.T) {
	root := t.TempDir()
	c, cv := buildFlakyCampaign(t, root)
	ts := newTestServer(t, root, cv, nil)
	defer ts.Close()

	var view map[string]any
	if status := getJSON(t, ts, "/api/campaigns/"+c.ID, &view); status != http.StatusOK {
		t.Fatalf("campaign status=%d", status)
	}
	if view["stale"] != false || view["effective_status"] != "flaky" {
		t.Fatalf("fresh campaign view mismatch: %+v", view)
	}
	fluct, ok := view["fluctuation"].(map[string]any)
	if !ok {
		t.Fatal("missing fluctuation evidence")
	}
	signals, ok := fluct["signals"].([]any)
	if !ok || len(signals) < 5 {
		t.Fatalf("expected fluctuation signals, got %+v", fluct["signals"])
	}
	attempts, ok := view["attempts"].([]any)
	if !ok || len(attempts) != 12 {
		t.Fatalf("expected 12 attempts, got %d", len(attempts))
	}
	if _, ok := view["minimal_reproduction"]; !ok {
		t.Fatal("flaky campaign should expose a minimal reproduction")
	}

	var attemptView map[string]any
	if status := getJSON(t, ts, "/api/campaigns/"+c.ID+"/attempts/2", &attemptView); status != http.StatusOK {
		t.Fatalf("attempt status=%d", status)
	}
	if _, ok := attemptView["attempt"]; !ok {
		t.Fatal("attempt response missing attempt")
	}

	var verify model.Verification
	if status := getJSON(t, ts, "/api/verify", &verify); status != http.StatusOK {
		t.Fatalf("verify status=%d", status)
	}
	if !verify.OK {
		t.Fatalf("archive verification failed: %+v", verify)
	}
}

func TestStaleCampaignExpiresAndRejectsDisposition(t *testing.T) {
	root := t.TempDir()
	c, cv := buildFlakyCampaign(t, root)
	cv.Fingerprint = strings.Repeat("b", 64)
	ts := newTestServer(t, root, cv, nil)
	defer ts.Close()

	var view map[string]any
	if status := getJSON(t, ts, "/api/campaigns/"+c.ID, &view); status != http.StatusOK {
		t.Fatalf("campaign status=%d", status)
	}
	if view["stale"] != true || view["effective_status"] != "expired" {
		t.Fatalf("stale campaign should be expired: %+v", view)
	}
	if view["auto_pass"] != false {
		t.Fatal("expired campaign must not keep auto_pass=true")
	}
	body := bytes.NewBufferString(`{"decision":"confirmed_flaky","actor":"tester","reason":"old"}`)
	resp, err := http.Post(ts.URL+"/api/campaigns/"+c.ID+"/dispositions", "application/json", body)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("stale disposition status=%d want 409", resp.StatusCode)
	}
}

func TestDispositionAndRunEndpoints(t *testing.T) {
	root := t.TempDir()
	c, cv := buildFlakyCampaign(t, root)
	base := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	n := 0
	runner := engine.NewRunnerWithCodeVersion(engine.Options{
		ArchiveRoot: root,
		Now: func() time.Time {
			n++
			return base.Add(time.Duration(n) * time.Millisecond)
		},
		IDFunc: func(prefix string, at time.Time) string { return prefix + "-http-run" },
	}, cv)
	ts := newTestServer(t, root, cv, runner)
	defer ts.Close()

	body := bytes.NewBufferString(`{"decision":"confirmed_flaky","actor":"tester","reason":"mixed axes"}`)
	resp, err := http.Post(ts.URL+"/api/campaigns/"+c.ID+"/dispositions", "application/json", body)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("disposition status=%d", resp.StatusCode)
	}
	var disposition map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&disposition); err != nil {
		t.Fatal(err)
	}
	if disposition["handling_state"] != "disposition_recorded" {
		t.Fatalf("unexpected handling state: %+v", disposition)
	}

	runBody := bytes.NewBufferString(`{"caller":"http-tester","target":"mock.unstable_sample_check","runs":2,"profile":{"seed":7,"random_failure_rate":0,"delay_min_ms":0,"delay_max_ms":0,"deadline_ms":1000,"lock_hold_min_ms":0,"lock_hold_max_ms":0,"lock_budget_ms":1000,"sleep_enabled":false},"note":"http run"}`)
	resp2, err := http.Post(ts.URL+"/api/campaigns", "application/json", runBody)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusCreated {
		t.Fatalf("run status=%d", resp2.StatusCode)
	}
}

func TestUnknownCampaignReturns404(t *testing.T) {
	root := t.TempDir()
	_, cv := buildFlakyCampaign(t, root)
	ts := newTestServer(t, root, cv, nil)
	defer ts.Close()
	if status := getJSON(t, ts, "/api/campaigns/missing", nil); status != http.StatusNotFound {
		t.Fatalf("missing campaign status=%d", status)
	}
}

func TestServerRefreshesFingerprintPerRequest(t *testing.T) {
	moduleDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(moduleDir, "go.mod"), []byte("module demo\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(moduleDir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cv, err := version.Capture(moduleDir)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	c, _ := buildFlakyCampaign(t, root)
	c.CodeVersion = cv
	if _, err := archive.SaveCampaign(root, c); err != nil {
		t.Fatal(err)
	}
	runner := engine.NewRunnerWithCodeVersion(engine.Options{
		ArchiveRoot: root,
		IDFunc:      func(prefix string, at time.Time) string { return prefix + "-rebind-test" },
	}, cv)
	srv, err := server.New(server.Options{ArchiveRoot: root, ModuleDir: moduleDir, Runner: runner})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	var list map[string]any
	if status := getJSON(t, ts, "/api/campaigns", &list); status != http.StatusOK {
		t.Fatalf("list status=%d", status)
	}
	if list["stale_count"].(float64) != 0 {
		t.Fatalf("campaign should be fresh at startup: %+v", list)
	}
	if err := os.WriteFile(filepath.Join(moduleDir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if status := getJSON(t, ts, "/api/campaigns", &list); status != http.StatusOK {
		t.Fatalf("list status=%d", status)
	}
	if list["stale_count"].(float64) != 1 {
		t.Fatalf("changed source should expire the campaign without restart: %+v", list)
	}
	runBody := bytes.NewBufferString(`{"caller":"http","target":"mock.unstable_sample_check","runs":2,"profile":{"seed":7,"random_failure_rate":0,"delay_min_ms":0,"delay_max_ms":0,"deadline_ms":1000,"lock_hold_min_ms":0,"lock_hold_max_ms":0,"lock_budget_ms":1000,"sleep_enabled":false}}`)
	resp, err := http.Post(ts.URL+"/api/campaigns", "application/json", runBody)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("run after source change status=%d", resp.StatusCode)
	}
	var runResult map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&runResult); err != nil {
		t.Fatal(err)
	}
	campaign := runResult["campaign"].(map[string]any)
	codeVersion := campaign["code_version"].(map[string]any)
	if codeVersion["fingerprint"] != list["current_fingerprint"] {
		t.Fatalf("new run should bind the refreshed fingerprint: got %v want %v", codeVersion["fingerprint"], list["current_fingerprint"])
	}
}
