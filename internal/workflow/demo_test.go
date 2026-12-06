package workflow_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lsafjasf/20261207/internal/workflow"
)

// TestRunDemoInTempDirs 跑完整剧情，要求全部不变量断言通过且产物落盘。
func TestRunDemoInTempDirs(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	outDir := filepath.Join(root, "artifacts")

	result, err := workflow.RunDemo(dataDir, outDir)
	if err != nil {
		t.Fatalf("RunDemo: %v", err)
	}
	if !result.AllPassed() {
		for _, c := range result.Checks {
			if !c.OK {
				t.Errorf("FAILED CHECK: %s — %s", c.Name, c.Detail)
			}
		}
		t.Fatalf("%d/%d checks passed", result.Artifact.ChecksPassed, result.Artifact.ChecksTotal)
	}
	if result.Artifact.ChecksTotal < 60 {
		t.Fatalf("expected at least 60 invariant checks, got %d", result.Artifact.ChecksTotal)
	}
	if _, err := os.Stat(filepath.Join(outDir, "chart-read-report.json")); err != nil {
		t.Fatalf("artifact report missing: %v", err)
	}
	for _, shot := range []string{"bar-high.png", "bar-low.png", "line-high.png", "line-low.png", "bar-broken.png", "bar-v2.png"} {
		if _, err := os.Stat(filepath.Join(outDir, "screenshots", shot)); err != nil {
			t.Errorf("screenshot missing %s: %v", shot, err)
		}
	}
	for _, name := range []string{"versions.json", "regions.json", "calibrations.json", "interpretations.json", "reports.json"} {
		if _, err := os.Stat(filepath.Join(dataDir, name)); err != nil {
			t.Errorf("JSON state file missing %s: %v", name, err)
		}
	}
}
