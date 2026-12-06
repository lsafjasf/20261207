package archive_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"flaky-evidence/internal/archive"
	"flaky-evidence/internal/engine"
	"flaky-evidence/internal/model"
)

func buildCampaign(t *testing.T) *model.Campaign {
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
		ArchiveRoot: t.TempDir(),
		Now: func() time.Time {
			n++
			return base.Add(time.Duration(n) * time.Millisecond)
		},
		IDFunc: func(prefix string, at time.Time) string { return prefix + "-archive-test" },
	}, cv)
	p := model.DefaultProfile()
	p.RandomFailureRate = 0
	p.DelayMinMS, p.DelayMaxMS = 0, 0
	p.DeadlineMS = 1000
	p.LockHoldMinMS, p.LockHoldMaxMS = 0, 0
	p.LockBudgetMS = 1000
	p.SleepEnabled = false
	c, err := runner.Run(model.CampaignRequest{Caller: "tester", Target: engine.DefaultTarget, Runs: 3, Profile: p})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSaveLoadAndVerifyReceipt(t *testing.T) {
	root := t.TempDir()
	c := buildCampaign(t)
	receipt, err := archive.SaveCampaign(root, c)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Algorithm != "sha256" || receipt.CampaignBytes == 0 {
		t.Fatalf("bad receipt: %+v", receipt)
	}
	if len(receipt.AttemptSHA256) != len(c.Attempts) {
		t.Fatalf("receipt attempt count=%d want %d", len(receipt.AttemptSHA256), len(c.Attempts))
	}
	loaded, err := archive.LoadCampaign(root, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ID != c.ID || len(loaded.Attempts) != len(c.Attempts) {
		t.Fatalf("loaded campaign mismatch: %+v", loaded)
	}
	v, err := archive.Verify(root)
	if err != nil {
		t.Fatal(err)
	}
	if !v.OK || v.CheckedCampaigns != 1 {
		t.Fatalf("verification should pass: %+v", v)
	}
	idx, err := archive.LoadIndex(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(idx.Campaigns) != 1 || idx.Campaigns[0].ReceiptID != receipt.ReceiptID {
		t.Fatalf("index mismatch: %+v", idx)
	}
}

func TestVerifyDetectsTamperingAndMissingAttempts(t *testing.T) {
	root := t.TempDir()
	c := buildCampaign(t)
	if _, err := archive.SaveCampaign(root, c); err != nil {
		t.Fatal(err)
	}
	attemptPath := archive.AttemptPath(root, c.ID, c.Attempts[0].ID)
	raw, err := os.ReadFile(attemptPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(attemptPath, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	v, err := archive.Verify(root)
	if err != nil {
		t.Fatal(err)
	}
	if v.OK || v.Campaigns[0].AttemptsOK {
		t.Fatalf("tampering should be detected: %+v", v)
	}

	if err := os.WriteFile(attemptPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(archive.CampaignDir(root, c.ID), archive.AttemptsDir, c.Attempts[1].ID+".json")); err != nil {
		t.Fatal(err)
	}
	v, err = archive.Verify(root)
	if err != nil {
		t.Fatal(err)
	}
	if v.OK {
		t.Fatal("missing attempt should fail verification")
	}
}

func TestDispositionsDoNotInvalidateReceipt(t *testing.T) {
	root := t.TempDir()
	c := buildCampaign(t)
	if _, err := archive.SaveCampaign(root, c); err != nil {
		t.Fatal(err)
	}
	ds := []model.Disposition{{
		ID: "dsp-test", CampaignID: c.ID, Decision: "confirmed_flaky",
		HandlingState: "disposition_recorded", RecordedAt: time.Now().UTC(),
	}}
	if err := archive.SaveDispositions(root, c.ID, ds); err != nil {
		t.Fatal(err)
	}
	loaded, err := archive.LoadDispositions(root, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 1 {
		t.Fatalf("dispositions not persisted: %+v", loaded)
	}
	v, err := archive.Verify(root)
	if err != nil {
		t.Fatal(err)
	}
	if !v.OK {
		t.Fatal("dispositions must not invalidate the sealed receipt")
	}
}
