package main

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"repomigrate/internal/migrate"
)

// demoSummary 是演示运行的完整归档汇总。
type demoSummary struct {
	Scenario     string                    `json:"scenario"`
	Receipt      *migrate.Receipt          `json:"receipt"`
	Rollbacks    []*migrate.RollbackRecord `json:"rollbacks"`
	Confirmation *migrate.Confirmation     `json:"confirmation,omitempty"`
}

// cmdDemo 执行可重复的端到端演示：重置运行态 -> 批次迁移 ->
// 回退校验失败 -> 回退确认拦截 -> 补充确认 -> 回退成功，并把汇总写入归档。
func cmdDemo(rest []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	fs.SetOutput(errOut)
	c := &commonFlags{}
	bindCommon(fs, c)
	if err := fs.Parse(rest); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	svc, err := migrate.NewService(c.config())
	if err != nil {
		fmt.Fprintf(errOut, "初始化失败: %v\n", err)
		return 1
	}
	if err := svc.ResetRuntime(); err != nil {
		fmt.Fprintf(errOut, "重置运行态失败: %v\n", err)
		return 1
	}

	fmt.Fprintln(out, "############ 阶段 1/4：按依赖顺序分批迁移（构建证据来自本地 mock）############")
	receipt, err := svc.Run()
	if err != nil {
		fmt.Fprintf(errOut, "迁移执行失败: %v\n", err)
		return 1
	}
	fmt.Fprint(out, migrate.RenderReceipt(receipt))

	rollbacks := []*migrate.RollbackRecord{}

	fmt.Fprintln(out, "\n############ 阶段 2/4：已发布版本回退重新校验（pay/ledger -> v3.0.0，mock 构建失败）############")
	rbReject, err := svc.Rollback(migrate.RollbackRequest{
		Repo: "pay/ledger", ToVersion: "v3.0.0", Operator: "demo-bot",
		Reason: "演示：回退目标必须重新读取本地 mock 构建结果校验",
	})
	if err != nil {
		fmt.Fprintf(errOut, "回退演示失败: %v\n", err)
		return 1
	}
	fmt.Fprint(out, migrate.RenderRollback(rbReject))
	rollbacks = append(rollbacks, rbReject)

	fmt.Fprintln(out, "\n############ 阶段 3/4：回退确认闸门（auth/token -> v2.0.1，受影响网关未确认）############")
	rbHold, err := svc.Rollback(migrate.RollbackRequest{
		Repo: "auth/token", ToVersion: "v2.0.1", Operator: "demo-bot",
		Reason: "演示：受影响仓库未确认时保留当前版本 v2.1.0",
	})
	if err != nil {
		fmt.Fprintf(errOut, "回退演示失败: %v\n", err)
		return 1
	}
	fmt.Fprint(out, migrate.RenderRollback(rbHold))
	rollbacks = append(rollbacks, rbHold)

	fmt.Fprintln(out, "\n############ 阶段 4/4：登记网关确认后重新回退（重新校验 + 闸门均通过）############")
	conf, err := svc.Confirm("edge/gateway", "auth/token", "v2.0.1", true,
		"gateway-oncall", "演示脚本：补充 auth/token v2.0.1 回退的网关兼容确认")
	if err != nil {
		fmt.Fprintf(errOut, "确认登记失败: %v\n", err)
		return 1
	}
	fmt.Fprintf(out, "已登记确认: %s 确认 %s@%s（by %s）\n", conf.Repo, conf.ForUpstream, conf.ForVersion, conf.ConfirmedBy)

	rbOK, err := svc.Rollback(migrate.RollbackRequest{
		Repo: "auth/token", ToVersion: "v2.0.1", Operator: "demo-bot",
		Reason: "确认补齐且重新校验通过后执行回退",
	})
	if err != nil {
		fmt.Fprintf(errOut, "回退演示失败: %v\n", err)
		return 1
	}
	fmt.Fprint(out, migrate.RenderRollback(rbOK))
	rollbacks = append(rollbacks, rbOK)

	summary := demoSummary{
		Scenario:     c.manifest,
		Receipt:      receipt,
		Rollbacks:    rollbacks,
		Confirmation: conf,
	}
	summaryPath := filepath.Join(c.archive, "demo-summary.json")
	if err := migrate.WriteJSONAtomic(summaryPath, summary); err != nil {
		fmt.Fprintf(errOut, "写入演示汇总失败: %v\n", err)
		return 1
	}

	finalState := svc.SnapshotState()
	fmt.Fprintln(out, "\n############ 演示结束：最终生效版本 ############")
	for _, id := range sortedRepoIDs(finalState) {
		fmt.Fprintf(out, "  %-16s %s\n", id, finalState[id])
	}
	fmt.Fprintf(out, "\n回执: %s（状态 %s）\n", receipt.ID, receipt.Status)
	fmt.Fprintf(out, "归档: %s\n", c.archive)
	fmt.Fprintf(out, "汇总: %s\n", summaryPath)
	fmt.Fprintln(out, "说明: 失败仓库已按批次回滚点恢复旧版本；后继批次暂停；未确认的切换均保留旧版本。")
	return 0
}

func sortedRepoIDs(m map[string]string) []string {
	ids := make([]string, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	for i := 1; i < len(ids); i++ {
		for j := i; j > 0 && ids[j-1] > ids[j]; j-- {
			ids[j-1], ids[j] = ids[j], ids[j-1]
		}
	}
	return ids
}
