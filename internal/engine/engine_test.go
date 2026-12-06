package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"skelgen/internal/mocksource"
	"skelgen/internal/plan"
	"skelgen/internal/spec"
)

func testSpec(t *testing.T) *spec.Spec {
	t.Helper()
	return &spec.Spec{
		Module:      "example.com/svc",
		GoVersion:   "1.24",
		TargetDir:   filepath.Join(t.TempDir(), "svc"),
		Templates:   []string{"go.mod", "main.go", "config.yaml", "openapi.yaml"},
		ServiceName: "svc",
		MaxFileMode: 0o644,
		MaxDirMode:  0o755,
	}
}

func fetchAll(t *testing.T, client *mocksource.Client, cfg *spec.Spec) ([]mocksource.Template, mocksource.Status) {
	t.Helper()
	ctx := context.Background()
	st, err := client.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var tpls []mocksource.Template
	var runs []int64
	for _, name := range cfg.Templates {
		tpl, err := client.FetchTemplate(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		tpls = append(tpls, tpl)
		runs = append(runs, tpl.RunNo)
	}
	rc, err := mocksource.VerifyRuns(st.RunNo, runs, 0)
	if err != nil {
		t.Fatal(err)
	}
	_ = rc
	return tpls, st
}

func TestApplyCreatesManifestAndRollbackDeletes(t *testing.T) {
	srv := mocksource.NewServer("")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	cfg := testSpec(t)
	cfg.MockBaseURL = ts.URL
	client, _ := mocksource.NewClient(ts.URL)
	tpls, st := fetchAll(t, client, cfg)
	rc, _ := mocksource.VerifyRuns(st.RunNo, runNums(tpls), 0)
	snap, err := plan.Build(plan.Input{
		Cfg: cfg, Templates: tpls, Status: st, RunCheck: rc,
		RunID: "run-1", CreatedAt: "now",
	})
	if err != nil {
		t.Fatal(err)
	}
	m, err := Apply(context.Background(), cfg, snap, Options{
		Revision: st.Revision, StatusRunNo: st.RunNo, RunCheckText: rc.String(),
	})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	for _, name := range cfg.Templates {
		if _, err := os.Stat(filepath.Join(cfg.TargetDir, name)); err != nil {
			t.Fatalf("expected %s written: %v", name, err)
		}
	}
	if m.Source.Revision != st.Revision || m.GoVersion != "1.24" {
		t.Fatalf("manifest provenance wrong: %+v", m.Source)
	}
	info, err := os.Stat(ManifestPath(cfg.TargetDir))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("manifest mode wrong: %v", info.Mode())
	}

	undone, err := Rollback(cfg.TargetDir)
	if err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if len(undone) != len(cfg.Templates) {
		t.Fatalf("rollback actions = %d, want %d", len(undone), len(cfg.Templates))
	}
	for _, name := range cfg.Templates {
		if _, err := os.Stat(filepath.Join(cfg.TargetDir, name)); !os.IsNotExist(err) {
			t.Fatalf("expected %s removed after rollback", name)
		}
	}
	if _, err := os.Stat(ManifestPath(cfg.TargetDir)); !os.IsNotExist(err) {
		t.Fatal("expected manifest removed after rollback")
	}
}

func TestSimulatedFailureRollsBackEverything(t *testing.T) {
	srv := mocksource.NewServer("")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	cfg := testSpec(t)
	cfg.MockBaseURL = ts.URL
	client, _ := mocksource.NewClient(ts.URL)
	tpls, st := fetchAll(t, client, cfg)
	rc, _ := mocksource.VerifyRuns(st.RunNo, runNums(tpls), 0)
	snap, err := plan.Build(plan.Input{
		Cfg: cfg, Templates: tpls, Status: st, RunCheck: rc,
		RunID: "run-fail", CreatedAt: "now",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(context.Background(), cfg, snap, Options{
		Revision: st.Revision, SimulateFailAfter: 2,
	}); err == nil {
		t.Fatal("expected simulated failure")
	}
	entries, err := os.ReadDir(cfg.TargetDir)
	if err != nil {
		t.Fatalf("target dir missing: %v", err)
	}
	for _, e := range entries {
		t.Errorf("file survived rollback: %s", e.Name())
	}
}

func TestModifiedTargetIsBlockedAndApplyRefuses(t *testing.T) {
	srv := mocksource.NewServer("")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	cfg := testSpec(t)
	cfg.MockBaseURL = ts.URL
	client, _ := mocksource.NewClient(ts.URL)

	build := func() *plan.Snapshot {
		tpls, st := fetchAll(t, client, cfg)
		rc, _ := mocksource.VerifyRuns(st.RunNo, runNums(tpls), 0)
		var baseline map[string]string
		if m, err := LoadManifest(cfg.TargetDir); err == nil {
			baseline = m.BaselineHashes()
		}
		snap, err := plan.Build(plan.Input{
			Cfg: cfg, Templates: tpls, Status: st, RunCheck: rc,
			RunID: "run", CreatedAt: "now", ExistingSHA: baseline,
		})
		if err != nil {
			t.Fatal(err)
		}
		return snap
	}

	snap := build()
	if _, err := Apply(context.Background(), cfg, snap, Options{Revision: mocksource.Revision}); err != nil {
		t.Fatalf("first Apply: %v", err)
	}

	target := filepath.Join(cfg.TargetDir, "config.yaml")
	original, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("user edits\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	blockedSnap := build()
	if !blockedSnap.Blocked {
		t.Fatal("expected blocked snapshot after user edit")
	}
	if _, err := Apply(context.Background(), cfg, blockedSnap, Options{}); err == nil {
		t.Fatal("Apply must refuse when the plan is blocked")
	}

	// Removing the user edit makes the file match the generated hash again.
	if err := os.WriteFile(target, original, 0o644); err != nil {
		t.Fatal(err)
	}
	if build().Blocked {
		t.Fatal("plan should be unblocked after restoring the original content")
	}
}

func TestReplaceRestoresOldContentOnRollback(t *testing.T) {
	srv := mocksource.NewServer("")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	cfg := testSpec(t)
	cfg.MockBaseURL = ts.URL
	client, _ := mocksource.NewClient(ts.URL)

	if err := os.MkdirAll(cfg.TargetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(cfg.TargetDir, "config.yaml")
	legacy := []byte("legacy: true\n")
	if err := os.WriteFile(target, legacy, 0o644); err != nil {
		t.Fatal(err)
	}

	sum := sha256.Sum256(legacy)
	seed := &Manifest{
		Version: 1, RunID: "seed", Entries: map[string]Entry{
			"config.yaml": {Name: "config.yaml", OldSHA256: hex.EncodeToString(sum[:]), OldExisted: true},
		},
	}
	raw, err := json.MarshalIndent(seed, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeAtomic(ManifestPath(cfg.TargetDir), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	tpls, st := fetchAll(t, client, cfg)
	rc, _ := mocksource.VerifyRuns(st.RunNo, runNums(tpls), 0)
	snap, err := plan.Build(plan.Input{
		Cfg: cfg, Templates: tpls, Status: st, RunCheck: rc,
		RunID: "run-replace", CreatedAt: "now",
		ExistingSHA: seed.BaselineHashes(),
	})
	if err != nil {
		t.Fatal(err)
	}
	var sawReplace bool
	for _, f := range snap.Files {
		if f.Name == "config.yaml" && f.Action == plan.ActionReplace {
			sawReplace = true
		}
	}
	if !sawReplace {
		t.Fatalf("expected replace action, snapshot blocked=%v reasons=%v",
			snap.Blocked, snap.BlockReasons)
	}
	if _, err := Apply(context.Background(), cfg, snap, Options{Revision: st.Revision}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	m, err := LoadManifest(cfg.TargetDir)
	if err != nil {
		t.Fatal(err)
	}
	if m.Entries["config.yaml"].OldContent != string(legacy) {
		t.Fatalf("old content not retained: %q", m.Entries["config.yaml"].OldContent)
	}
	if _, err := Rollback(cfg.TargetDir); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	restored, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(restored) != string(legacy) {
		t.Fatalf("rollback did not restore old value: %q", string(restored))
	}
}

func runNums(tpls []mocksource.Template) []int64 {
	out := make([]int64, len(tpls))
	for i, tpl := range tpls {
		out[i] = tpl.RunNo
	}
	return out
}
