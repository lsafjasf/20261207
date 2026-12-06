// Command demo runs the complete, deterministic local scenario for the
// preference-correction cache impact service and verifies every invariant
// from the task brief. It writes the JSON record files under -data (default
// ./data) and a machine-readable check report under -out.
//
//	go run ./cmd/demo
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/lsafjasf/20261207/internal/engine"
	"github.com/lsafjasf/20261207/internal/mock"
	"github.com/lsafjasf/20261207/internal/model"
	"github.com/lsafjasf/20261207/internal/store"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "demo error: "+format+"\n", args...)
	os.Exit(2)
}

func main() {
	dataDir := flag.String("data", "data", "directory for JSON record files")
	outPath := flag.String("out", "out/demo-result.json", "machine-readable check result path")
	flag.Parse()

	base := time.Date(2026, 12, 7, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))
	clk := &fakeClock{t: base}
	src := mock.New()

	eng, err := engine.New(*dataDir, src, clk.Now)
	if err != nil {
		fatalf("open engine: %v", err)
	}
	checks := &reporter{}

	fmt.Println("==============================================================")
	fmt.Println(" 偏好纠正 → 引用图影响定位 / 租约核对 / 待重算 / JSON 记录")
	fmt.Println("==============================================================")

	fmt.Println("\n[步骤 0] 本地 mock 播种：旧偏好 golang v1 + 9 节点引用图 + 已发送历史 + 2 个租约")
	seed, err := eng.SeedMockScenario()
	if err != nil {
		fatalf("seed: %v", err)
	}
	fmt.Printf("  节点=%d 边=%d 已发送事件=%s 租约=%v 数据目录=%s\n",
		seed.Nodes, seed.Edges, seed.SentEventID, seed.Locks, seed.DataDir)
	checks.Check("场景包含 9 个引用图节点", seed.Nodes == 9, fmt.Sprintf("nodes=%d", seed.Nodes))
	checks.Check("场景包含 11 条引用边", seed.Edges == 11, fmt.Sprintf("edges=%d", seed.Edges))

	// Seed runs against the healthy old profile; inject the new-topic upstream
	// fault afterwards so the correction pass retains an exception item.
	src.SetFault(engine.NodeRecVideos, true, "模拟异常：视频目录上游对 rust 主题返回 503")

	fmt.Println("\n[步骤 1] 时钟前进 2h：30 分钟缓存迁移租约已过期；4 小时复核租约仍有效")
	clk.Advance(2 * time.Hour)

	fmt.Println("\n[步骤 2] 用户纠正偏好：feed.topic golang(v1) → rust(v2)，执行影响定位与对账")
	report, err := eng.CorrectPreference(engine.CorrectRequest{
		UserID:   engine.UserID,
		Key:      engine.PreferenceKey,
		NewValue: engine.NewTopic,
		Reason:   "用户反馈：不再关注 Go，希望改为关注 Rust 系统编程",
		Operator: "u-1001",
	})
	if err != nil {
		fatalf("correct: %v", err)
	}
	printReport(report)

	verifyAfterCorrection(eng, checks, report)

	fmt.Println("\n[步骤 3] 本地 mock 上游恢复，重试待重算异常项并级联刷新缓存")
	src.SetFault(engine.NodeRecVideos, false, "")
	retry, err := eng.RetryPending(engine.NodeRecVideos)
	if err != nil {
		fatalf("retry: %v", err)
	}
	fmt.Printf("  重试结果 ok=%v 尝试次数=%d 更新对象=%v\n", retry.OK, retry.Item.Attempts, retry.UpdatedObjects)
	verifyAfterRetry(eng, checks, retry)

	fmt.Println("\n[步骤 4] 核对 JSON 文件记录并重新打开存储做持久化验证")
	jsonFiles := listJSONFiles(*dataDir)
	expectedFiles := []string{
		"graph.json", "objects.json", "preferences.json", "corrections.json",
		"locks.json", "rollback_points.json", "history.json",
		"pending_recompute.json", "reconcile_reports.json",
	}
	for _, name := range expectedFiles {
		_, statErr := os.Stat(filepath.Join(*dataDir, name))
		checks.Check("JSON 记录文件存在: "+name, statErr == nil, "")
	}
	reloaded, err := store.Open(*dataDir)
	if err != nil {
		fatalf("reopen store: %v", err)
	}
	reloadOK := false
	reloaded.View(func(st *store.State) error {
		reloadOK = len(st.Corrections) == 1 &&
			len(st.Locks) == 2 && len(st.Rollbacks) == 1 &&
			len(st.Pending) == 1 && st.Pending[0].Status == model.PendingStatusResolved &&
			len(st.Pending[0].Executions) == 2 &&
			len(st.History) == 6 && len(st.Reports) == 1
		return nil
	})
	checks.Check("重新打开 JSON 存储后全部记录与执行历史完整", reloadOK, "corrections/locks/rollbacks/pending/history/reports")

	fmt.Println("\n[步骤 5] 执行回退点：恢复旧偏好与对象旧值（回退点 JSON 仍保留旧值）")
	var rbID string
	viewState(eng, func(st *store.State) {
		if len(st.Corrections) > 0 {
			rbID = st.Corrections[0].RollbackPointID
		}
	})
	rbRes, err := eng.Rollback(rbID)
	if err != nil {
		fatalf("rollback: %v", err)
	}
	fmt.Printf("  回退点=%s 恢复偏好=%q(v%d) 恢复对象数=%d\n",
		rbRes.PointID, rbRes.PreferenceValue, rbRes.PreferenceVersion, len(rbRes.RestoredObjects))
	verifyAfterRollback(eng, checks, rbRes, *dataDir)

	final := map[string]any{}
	viewState(eng, func(st *store.State) {
		for id, obj := range st.Objects {
			final[id] = map[string]any{
				"content_version": obj.ContentVersion,
				"status":          obj.Status,
				"preview":         clip(obj.Content, 70),
			}
		}
	})
	result := demoResult{
		GeneratedAt: time.Now(), DataDir: *dataDir, BaseTime: base,
		Checks: checks.checks, Failed: checks.Failed(),
		Counts: report.Counts, JSONFiles: jsonFiles, Final: final,
	}
	if err := writeDemoResult(*outPath, result); err != nil {
		fatalf("write result: %v", err)
	}

	fmt.Println("\n--------------------------------------------------------------")
	fmt.Printf(" 核对完成：%d 项断言，失败 %d 项；机器结果写入 %s\n",
		len(checks.checks), checks.Failed(), *outPath)
	fmt.Printf(" JSON 记录目录：%s（%d 个 JSON 文件）\n", *dataDir, len(jsonFiles))
	if checks.Failed() > 0 {
		fmt.Println(" DEMO FAILED：存在未通过的不变量")
		os.Exit(1)
	}
	fmt.Println(" DEMO OK：偏好纠正影响范围、租约、待重算、历史与回退全部符合预期")
}
