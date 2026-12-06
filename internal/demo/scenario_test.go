package demo_test

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"prefexplain/internal/demo"
)

const goldenRunID = "run-20261206T173218.280046749-6375fb"

func frozenClock() time.Time {
	return time.Date(2026, 12, 6, 17, 32, 18, 280046749, time.UTC)
}

var hashSuffixPattern = regexp.MustCompile(`-[0-9a-f]{6}\.json`)

func normalizeTranscript(text string) string {
	return hashSuffixPattern.ReplaceAllString(text, "-HASH.json")
}

func TestScenarioAllChecksPass(t *testing.T) {
	var output bytes.Buffer
	report, err := demo.Run(&output, demo.Options{
		Root:           t.TempDir(),
		Now:            frozenClock(),
		RunID:          goldenRunID,
		CleanSnapshots: true,
	})
	if err != nil {
		t.Fatalf("demo run: %v", err)
	}
	if report.Fail != 0 {
		t.Fatalf("demo had %d failed checks; output:\n%s", report.Fail, output.String())
	}
	if report.Pass != 14 {
		t.Errorf("passed checks = %d, want 14", report.Pass)
	}
	if len(report.SnapshotFiles) != 2 {
		t.Errorf("snapshot files = %d, want 2", len(report.SnapshotFiles))
	}
	for _, want := range []string{
		"DEMO_OK: 场景流程与隐私/同步不变量全部通过",
		"[anomaly] 异常项 4 个",
		"[delete] pref-health 已删除（v2），同步失效理由 2 条",
	} {
		if !bytes.Contains(output.Bytes(), []byte(want)) {
			t.Errorf("transcript missing %q", want)
		}
	}
}

func TestScenarioMatchesGoldenLog(t *testing.T) {
	goldenPath := filepath.Join("..", "..", "artifacts", "runs", "demo.log")
	goldenRaw, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Skipf("golden demo.log not available at %s: %v", goldenPath, err)
	}

	var output bytes.Buffer
	report, err := demo.Run(&output, demo.Options{
		Root:           t.TempDir(),
		Now:            frozenClock(),
		RunID:          goldenRunID,
		CleanSnapshots: true,
	})
	if err != nil {
		t.Fatalf("demo run: %v", err)
	}
	if report.Fail != 0 {
		t.Fatalf("demo checks failed: %d", report.Fail)
	}

	got := normalizeTranscript(output.String())
	want := normalizeTranscript(string(goldenRaw))
	if got != want {
		t.Fatalf("transcript differs from golden demo.log after hash normalization")
	}
}

func TestScenarioWithWallClockAlsoPasses(t *testing.T) {
	var output bytes.Buffer
	report, err := demo.Run(&output, demo.Options{
		Root:           t.TempDir(),
		CleanSnapshots: true,
	})
	if err != nil {
		t.Fatalf("demo run with wall clock: %v", err)
	}
	if report.Fail != 0 {
		t.Fatalf("wall-clock demo had %d failures:\n%s", report.Fail, output.String())
	}
}
