package store

import (
	"os"
	"path/filepath"
	"testing"

	"datasetreview/internal/domain"
)

func TestUpdatePersistsAndReloads(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, samplesFile), `{"samples":[{"id":"img-0001","status":"disputed","license":"CC-BY-4.0"}]}`)
	mustWrite(t, filepath.Join(dir, targetsFile), `{"targets":[]}`)
	mustWrite(t, filepath.Join(dir, bboxesFile), `{"bboxes":[]}`)

	st, err := Open(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	smp, err := st.Get("img-0001")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	smp.Status = domain.StatusQuarantined
	smp.Arbitrations = []domain.Arbitration{{Arbitrator: "reviewer-chen", Decision: domain.DecisionQuarantine}}
	if err := st.Update(smp); err != nil {
		t.Fatalf("update: %v", err)
	}

	// No leftover temp files after the atomic rename.
	if _, err := os.Stat(filepath.Join(dir, samplesFile+".tmp")); !os.IsNotExist(err) {
		t.Fatalf("temp file should be renamed away, stat err=%v", err)
	}

	reloaded, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	got, err := reloaded.Get("img-0001")
	if err != nil {
		t.Fatalf("get after reload: %v", err)
	}
	if got.Status != domain.StatusQuarantined || got.Arbitrations[0].Arbitrator != "reviewer-chen" {
		t.Fatalf("persisted state mismatch: %+v", got)
	}
}

func TestMissingSamplesFileStartsEmpty(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, bboxesFile), `{"bboxes":[]}`)
	st, err := Open(dir)
	if err != nil {
		t.Fatalf("open with missing optional files: %v", err)
	}
	if len(st.Samples()) != 0 || len(st.Targets()) != 0 {
		t.Fatal("expected empty samples and targets")
	}
}

func mustWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
