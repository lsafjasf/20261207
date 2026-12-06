package migrate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// canonicalService 用仓库内 mock/scenario.json 构造服务，所有输出写入临时目录。
func canonicalService(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	svc, err := NewService(Config{
		ManifestPath:       filepath.Join("..", "..", "mock", "scenario.json"),
		ArchiveDir:         filepath.Join(dir, "archive"),
		StatePath:          filepath.Join(dir, "data", "state.json"),
		ConfirmOverlayPath: filepath.Join(dir, "data", "confirmations.json"),
	})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return svc
}

func TestCanonicalScenarioBatchRun(t *testing.T) {
	svc := canonicalService(t)
	if err := svc.ResetRuntime(); err != nil {
		t.Fatalf("ResetRuntime: %v", err)
	}
	receipt, err := svc.Run()
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if receipt.Status != "partial" {
		t.Fatalf("回执状态 = %s, want partial", receipt.Status)
	}
	wantCounts := ReceiptSummary{
		Repositories: 7, Batches: 3, Migrated: 3, RolledBack: 1, Retained: 1, Paused: 2,
		BatchesSucceeded: 1, BatchesFailed: 1, BatchesPaused: 1, Blockers: 4,
	}
	if !reflect.DeepEqual(receipt.Summary, wantCounts) {
		t.Fatalf("摘要 = %+v, want %+v", receipt.Summary, wantCounts)
	}

	wantRepoOrder := [][]string{
		{"notify/mailer", "platform/kit"},
		{"auth/token", "jobs/scheduler", "pay/ledger"},
		{"edge/gateway", "ingest/worker"},
	}
	wantBatchStatus := []string{StatusBatchSucceeded, StatusBatchFailed, StatusBatchPaused}
	if len(receipt.Batches) != 3 {
		t.Fatalf("批次数 = %d", len(receipt.Batches))
	}
	for i, b := range receipt.Batches {
		if !reflect.DeepEqual(b.RepoIDs, wantRepoOrder[i]) {
			t.Fatalf("批次 %d 仓库顺序 = %v, want %v", i+1, b.RepoIDs, wantRepoOrder[i])
		}
		if b.Status != wantBatchStatus[i] {
			t.Fatalf("批次 %d 状态 = %s, want %s", i+1, b.Status, wantBatchStatus[i])
		}
	}

	state := svc.SnapshotState()
	wantState := map[string]string{
		"notify/mailer":  "v1.1.0", // 确认通过，迁移成功
		"platform/kit":   "v1.5.0", // 迁移成功
		"auth/token":     "v2.1.0", // 同批成功
		"jobs/scheduler": "v2.3.0", // 受影响 worker 未确认 -> 保留旧版
		"pay/ledger":     "v3.1.0", // 构建失败 -> 回滚点恢复
		"edge/gateway":   "v1.9.0", // 后继批次暂停
		"ingest/worker":  "v0.9.0", // 后继批次暂停
	}
	if !reflect.DeepEqual(state, wantState) {
		t.Fatalf("最终状态 = %v, want %v", state, wantState)
	}
	// 不变量：任何仓库都不得停留在“已切换但未校验”的半升级状态。
	for _, r := range svc.Manifest().Repositories {
		v := state[r.ID]
		if v != r.CurrentVersion && v != r.TargetVersion {
			t.Fatalf("仓库 %s 处于半升级版本 %s（当前 %s / 目标 %s）", r.ID, v, r.CurrentVersion, r.TargetVersion)
		}
	}

	codes := map[string]bool{}
	for _, bl := range receipt.Blockers {
		codes[bl.Code] = true
	}
	for _, want := range []string{CodeBuildFailed, CodeUnconfirmedAffected, CodePredecessorBatchFailed} {
		if !codes[want] {
			t.Fatalf("回执缺少阻塞项代码 %s; 实际 %v", want, codes)
		}
	}

	archDir := svc.Archiver().Dir
	for i := 1; i <= 3; i++ {
		for _, suffix := range []string{"execution.json", "rollback.json"} {
			p := filepath.Join(archDir, "batches", batchFileName(i, suffix))
			if _, err := os.Stat(p); err != nil {
				t.Fatalf("归档文件缺失 %s: %v", p, err)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(archDir, "receipt.json")); err != nil {
		t.Fatalf("receipt.json 缺失: %v", err)
	}

	rbRaw, err := os.ReadFile(filepath.Join(archDir, "batches", "batch-02.rollback.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rbArchive RollbackArchive
	if err := json.Unmarshal(rbRaw, &rbArchive); err != nil {
		t.Fatalf("解析 batch-02.rollback.json: %v", err)
	}
	var payPoint, schedPoint *RollbackPoint
	for _, p := range rbArchive.Points {
		switch p.Repo {
		case "pay/ledger":
			payPoint = p
		case "jobs/scheduler":
			schedPoint = p
		}
	}
	if payPoint == nil || !payPoint.Applied || !payPoint.Restored {
		t.Fatalf("pay 回滚点应记录 applied+restored: %+v", payPoint)
	}
	if payPoint.RestoreEvidence != "mock-build-ledger-320-fail" {
		t.Fatalf("pay 恢复证据 = %q", payPoint.RestoreEvidence)
	}
	if payPoint.FromVersion != "v3.1.0" || payPoint.StateSnapshot["pay/ledger"] != "v3.1.0" {
		t.Fatalf("pay 回滚点版本/快照错误: %+v", payPoint)
	}
	if schedPoint == nil || schedPoint.Applied || schedPoint.Restored {
		t.Fatalf("scheduler 被闸门拦截，不应应用切换: %+v", schedPoint)
	}
}

func batchFileName(index int, suffix string) string {
	return BatchID(index) + "." + suffix
}

func TestRollbackLifecycleWithReverificationAndConfirmation(t *testing.T) {
	svc := canonicalService(t)
	if err := svc.ResetRuntime(); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Run(); err != nil {
		t.Fatal(err)
	}

	// 回退目标 mock 构建失败 -> rejected，版本不变。
	rbReject, err := svc.Rollback(RollbackRequest{Repo: "pay/ledger", ToVersion: "v3.0.0", Operator: testOperator})
	if err != nil {
		t.Fatalf("Rollback reject: %v", err)
	}
	if rbReject.Status != StatusRollbackRejected {
		t.Fatalf("pay 回退状态 = %s, want rejected", rbReject.Status)
	}
	if rbReject.ReverifyBuild == nil || rbReject.ReverifyBuild.BuildID != "mock-build-ledger-300-fail" {
		t.Fatalf("应携带 v3.0.0 重新校验构建证据: %+v", rbReject.ReverifyBuild)
	}
	if got := svc.SnapshotState()["pay/ledger"]; got != "v3.1.0" {
		t.Fatalf("拒绝回退后 pay 版本 = %s, want v3.1.0", got)
	}
	if rbReject.ArchivePath == "" {
		t.Fatal("拒绝的回退也应归档并回填路径")
	}

	// auth 回退到 v2.0.1：构建与约束通过，但网关未确认 -> held，保留 v2.1.0。
	rbHold, err := svc.Rollback(RollbackRequest{Repo: "auth/token", ToVersion: "v2.0.1", Operator: testOperator})
	if err != nil {
		t.Fatalf("Rollback hold: %v", err)
	}
	if rbHold.Status != StatusRollbackHeld {
		t.Fatalf("auth 回退状态 = %s, want held", rbHold.Status)
	}
	if svc.SnapshotState()["auth/token"] != "v2.1.0" {
		t.Fatal("确认闸门未过时必须保留当前版本 v2.1.0")
	}
	gatePending := false
	for _, cc := range rbHold.ConfirmationChecks {
		if cc.AffectedRepo == "edge/gateway" && cc.ForVersion == "v2.0.1" && !cc.Confirmed {
			gatePending = true
		}
	}
	if !gatePending {
		t.Fatalf("应记录 edge/gateway 对 auth@v2.0.1 未确认: %+v", rbHold.ConfirmationChecks)
	}
	for _, cc := range rbHold.ConstraintChecks {
		if !cc.Satisfied {
			t.Fatalf("回退候选约束应全部满足: %+v", cc)
		}
	}

	// 补充确认后重新回退 -> succeeded。
	if _, err := svc.Confirm("edge/gateway", "auth/token", "v2.0.1", true, testOperator, "test 确认"); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	rbOK, err := svc.Rollback(RollbackRequest{Repo: "auth/token", ToVersion: "v2.0.1", Operator: testOperator})
	if err != nil {
		t.Fatalf("Rollback ok: %v", err)
	}
	if rbOK.Status != StatusRollbackSucceeded {
		t.Fatalf("补确认后回退状态 = %s, want succeeded; blockers=%+v", rbOK.Status, rbOK.Blockers)
	}
	if got := svc.SnapshotState()["auth/token"]; got != "v2.0.1" {
		t.Fatalf("回退成功后 auth = %s, want v2.0.1", got)
	}
	if _, err := os.Stat(rbOK.ArchivePath); err != nil {
		t.Fatalf("回退归档文件不存在 %s: %v", rbOK.ArchivePath, err)
	}
	if _, err := os.Stat(svc.cfg.ConfirmOverlayPath); err != nil {
		t.Fatalf("确认覆盖层未持久化: %v", err)
	}

	// 错误输入。
	if _, err := svc.Rollback(RollbackRequest{Repo: "does/not-exist", ToVersion: "v1.0.0"}); err == nil {
		t.Fatal("未知仓库回退应返回错误")
	}
	if _, err := svc.Rollback(RollbackRequest{Repo: "auth/token", ToVersion: "v2.0.1"}); err == nil {
		t.Fatal("目标版本与当前版本相同时应返回错误")
	}
}

const testOperator = "go-test"
