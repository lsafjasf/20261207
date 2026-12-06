package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func repoMockManifest(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法定位测试文件")
	}
	root := filepath.Dir(thisFile)
	return filepath.Join(root, "mock", "scenario.json")
}

func TestCLIDemoProducesFullEvidenceChain(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{
		"demo",
		"-manifest", repoMockManifest(t),
		"-archive", filepath.Join(dir, "archive"),
		"-state", filepath.Join(dir, "data", "state.json"),
		"-confirm-overlay", filepath.Join(dir, "data", "confirmations.json"),
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("demo 退出码 = %d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"状态: partial",
		"[批次 1] batch-01 状态=succeeded",
		"[批次 2] batch-02 状态=failed",
		"[批次 3] batch-03 状态=paused",
		"jobs/scheduler", "affected_repo_unconfirmed",
		"pay/ledger", "rolled_back", "mock-build-ledger-320-fail",
		"结果: rejected", "mock-build-ledger-300-fail",
		"结果: held", "rollback_confirmation_required",
		"结果: succeeded", "mock-build-auth-201-baseline",
		"归档: " + filepath.Join(dir, "archive"),
	} {
		if !strings.Contains(out, want) {
			t.Errorf("demo 输出缺少 %q\n输出片段:\n%s", want, out)
		}
	}

	archiveDir := filepath.Join(dir, "archive")
	for _, name := range []string{
		"receipt.json", "plan.json", "demo-summary.json",
		filepath.Join("batches", "batch-01.execution.json"),
		filepath.Join("batches", "batch-01.rollback.json"),
		filepath.Join("batches", "batch-02.execution.json"),
		filepath.Join("batches", "batch-02.rollback.json"),
		filepath.Join("batches", "batch-03.execution.json"),
		filepath.Join("batches", "batch-03.rollback.json"),
	} {
		if _, err := os.Stat(filepath.Join(archiveDir, name)); err != nil {
			t.Errorf("归档文件缺失 %s: %v", name, err)
		}
	}
	var summary struct {
		Receipt struct {
			Status string `json:"status"`
		} `json:"receipt"`
		Rollbacks []struct {
			Status string `json:"status"`
		} `json:"rollbacks"`
	}
	raw, err := os.ReadFile(filepath.Join(archiveDir, "demo-summary.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &summary); err != nil {
		t.Fatal(err)
	}
	if summary.Receipt.Status != "partial" || len(summary.Rollbacks) != 3 {
		t.Fatalf("demo 汇总异常: %+v", summary)
	}

	stateRaw, err := os.ReadFile(filepath.Join(dir, "data", "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var state struct {
		Versions map[string]string `json:"versions"`
	}
	if err := json.Unmarshal(stateRaw, &state); err != nil {
		t.Fatal(err)
	}
	if state.Versions["auth/token"] != "v2.0.1" {
		t.Fatalf("demo 结束 auth/token = %s, want v2.0.1", state.Versions["auth/token"])
	}
	if state.Versions["pay/ledger"] != "v3.1.0" {
		t.Fatalf("demo 结束 pay/ledger = %s, want v3.1.0", state.Versions["pay/ledger"])
	}
}

func TestCLIPlanCommand(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{
		"plan",
		"-manifest", repoMockManifest(t),
		"-archive", filepath.Join(dir, "archive"),
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("plan 退出码 = %d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "迁移计划 mig-20261207-0041") || !strings.Contains(out, "[批次 3]") {
		t.Fatalf("plan 输出不符合预期:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "archive", "plan.json")); err != nil {
		t.Fatalf("plan.json 应归档: %v", err)
	}
}

func TestCLIUsageAndValidation(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := runCLI([]string{"unknown-command"}, &stdout, &stderr); code != 2 {
		t.Fatalf("未知命令退出码 = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "未知子命令") {
		t.Fatalf("应提示未知子命令: %s", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := runCLI([]string{"rollback"}, &stdout, &stderr); code != 2 {
		t.Fatalf("rollback 缺参数退出码 = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "需要 -repo 与 -to") {
		t.Fatalf("应提示缺少参数: %s", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := runCLI([]string{"--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("--help 退出码 = %d", code)
	}
	if !strings.Contains(stdout.String(), "repomigrate") {
		t.Fatal("帮助文本应包含程序名")
	}
}
