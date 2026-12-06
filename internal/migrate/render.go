package migrate

import (
	"fmt"
	"strings"
)

// RenderPlan 把依赖计划渲染为中文文本（CLI plan 子命令使用）。
func RenderPlan(p *Plan) string {
	var b strings.Builder
	fmt.Fprintf(&b, "迁移计划 %s（%s）\n", p.RunID, p.Title)
	fmt.Fprintf(&b, "生成时间: %s\n", p.GeneratedAt.Format("2006-01-02 15:04:05 UTC"))
	fmt.Fprintf(&b, "依赖边: %d 条；批次: %d 个；计划阻塞项: %d 个\n", len(p.Edges), len(p.Batches), len(p.Blockers))
	for _, bp := range p.Batches {
		fmt.Fprintf(&b, "\n[批次 %d] %s 层%d 仓库 %d 个: %s\n", bp.Index, bp.BatchID, bp.Layer, len(bp.RepoIDs), strings.Join(bp.RepoIDs, ", "))
		for _, id := range bp.RepoIDs {
			rp := p.RepoPlanByID(id)
			if rp == nil {
				continue
			}
			fmt.Fprintf(&b, "  - %s  %s -> %s\n", id, rp.FromVersion, rp.ToVersion)
			for _, cc := range rp.ConstraintChecks {
				mark := "OK"
				if !cc.Satisfied {
					mark = "VIOLATION"
				}
				fmt.Fprintf(&b, "      约束 [%s] %s %s（实际 %s）: %s\n", mark, cc.Repo, cc.Require, cc.Actual, cc.Owner+"@"+cc.Version)
			}
			for _, cc := range rp.ConfirmationChecks {
				if cc.Confirmed {
					fmt.Fprintf(&b, "      确认 OK: %s 已确认 %s@%s（%s）\n", cc.AffectedRepo, cc.ForUpstream, cc.ForVersion, cc.ConfirmedBy)
				} else {
					fmt.Fprintf(&b, "      确认 PENDING: 受影响仓库 %s 未确认 %s@%s\n", cc.AffectedRepo, cc.ForUpstream, cc.ForVersion)
				}
			}
			if rp.BuildPreview != nil {
				bp2 := rp.BuildPreview
				fmt.Fprintf(&b, "      mock 构建: %s %s %s（%dms）\n", bp2.BuildID, bp2.Result, bp2.Version, bp2.DurationMS)
			}
			for _, bl := range rp.Blockers {
				fmt.Fprintf(&b, "      阻塞 [%s] %s\n", bl.Code, bl.Message)
			}
		}
	}
	if len(p.Blockers) > 0 {
		b.WriteString("\n=== 计划阻塞项汇总 ===\n")
		for _, bl := range p.Blockers {
			fmt.Fprintf(&b, "[%s][批次%d][%s] %s%s\n", bl.Severity, bl.Batch, bl.Code, bl.Message, evidenceSuffix(bl.Evidence))
		}
	}
	return b.String()
}

// RenderReceipt 把处理回执渲染为带运行证据的中文文本。
func RenderReceipt(r *Receipt) string {
	var b strings.Builder
	fmt.Fprintf(&b, "处理回执 %s\n", r.ID)
	fmt.Fprintf(&b, "运行: %s  %s\n", r.RunID, r.Title)
	fmt.Fprintf(&b, "状态: %s  开始 %s  结束 %s\n", r.Status,
		r.StartedAt.Format("15:04:05"), r.FinishedAt.Format("15:04:05"))
	s := r.Summary
	fmt.Fprintf(&b, "摘要: 仓库 %d（迁移 %d / 回滚恢复 %d / 保留旧版 %d / 暂停 %d）；批次 %d（成功 %d / 失败 %d / 暂停 %d）；阻塞项 %d\n",
		s.Repositories, s.Migrated, s.RolledBack, s.Retained, s.Paused,
		s.Batches, s.BatchesSucceeded, s.BatchesFailed, s.BatchesPaused, s.Blockers)
	for _, batch := range r.Batches {
		fmt.Fprintf(&b, "\n===== [批次 %d] %s 状态=%s =====\n", batch.BatchIndex, batch.BatchID, batch.Status)
		for _, rec := range batch.Records {
			fmt.Fprintf(&b, "● %s（%s） %s -> %s => 最终 %s [%s]\n",
				rec.RepoID, rec.Name, rec.FromVersion, rec.TargetVersion, rec.FinalVersion, rec.Status)
			if rec.RollbackPointID != "" {
				fmt.Fprintf(&b, "  回滚点: %s\n", rec.RollbackPointID)
			}
			if rec.Build != nil {
				bl := rec.Build
				fmt.Fprintf(&b, "  运行证据: mock 构建 %s=%s buildId=%s 耗时=%dms", bl.Repo+"@"+bl.Version, bl.Result, bl.BuildID, bl.DurationMS)
				if bl.Tests != nil {
					fmt.Fprintf(&b, " 测试 %d/%d 通过", bl.Tests.Passed, bl.Tests.Total)
				}
				if bl.Checksum != "" {
					fmt.Fprintf(&b, " 校验和=%s", shortChecksum(bl.Checksum))
				}
				b.WriteString("\n")
				if bl.Error != "" {
					fmt.Fprintf(&b, "  构建错误: %s\n", bl.Error)
				}
				for _, ev := range bl.Evidence {
					fmt.Fprintf(&b, "    evidence: %s\n", ev)
				}
			}
			for _, act := range rec.Actions {
				fmt.Fprintf(&b, "  %02d %-16s %-9s %s\n", act.Seq, act.Kind, act.Status, act.Message)
			}
			for _, blk := range rec.Blockers {
				fmt.Fprintf(&b, "  阻塞项 [%s] %s%s\n", blk.Code, blk.Message, evidenceSuffix(blk.Evidence))
			}
		}
		for _, blk := range batch.Blockers {
			if len(recHasBlocker(batch.Records, blk)) == 0 {
				fmt.Fprintf(&b, "  批次阻塞 [%s] %s\n", blk.Code, blk.Message)
			}
		}
	}
	b.WriteString("\n=== 阻塞项与批次汇总 ===\n")
	if len(r.Blockers) == 0 {
		b.WriteString("无阻塞项，全部批次按依赖顺序完成。\n")
	} else {
		for _, blk := range r.Blockers {
			fmt.Fprintf(&b, "[%s] 批次%d %s%s — %s%s\n",
				blk.Severity, blk.Batch, blk.Repo, subjectSuffix(blk.Subject), blk.Message, evidenceSuffix(blk.Evidence))
		}
	}
	if r.ArchiveDir != "" {
		fmt.Fprintf(&b, "\n归档目录: %s（receipt.json、batches/batch-N.execution.json、batches/batch-N.rollback.json）\n", r.ArchiveDir)
	}
	return b.String()
}

// RenderRollback 渲染显式回退记录。
func RenderRollback(r *RollbackRecord) string {
	var b strings.Builder
	fmt.Fprintf(&b, "回退处理记录 %s\n", r.ID)
	fmt.Fprintf(&b, "请求: %s -> %s（操作人 %s）\n", r.Request.Repo, r.Request.ToVersion, orDash(r.Operator))
	switch r.Status {
	case StatusRollbackSucceeded:
		fmt.Fprintf(&b, "结果: %s（已切换 %s -> %s）\n", r.Status, r.FromVersion, r.ToVersion)
	default:
		fmt.Fprintf(&b, "结果: %s（未切换，保留当前版本 %s）\n", r.Status, r.FromVersion)
	}
	if r.Reason != "" {
		fmt.Fprintf(&b, "原因: %s\n", r.Reason)
	}
	if r.ReverifyBuild != nil {
		bl := r.ReverifyBuild
		fmt.Fprintf(&b, "重新校验构建: %s %s buildId=%s", bl.Version, bl.Result, bl.BuildID)
		if bl.Tests != nil {
			fmt.Fprintf(&b, " 测试 %d/%d", bl.Tests.Passed, bl.Tests.Total)
		}
		b.WriteString("\n")
		if bl.Error != "" {
			fmt.Fprintf(&b, "校验错误: %s\n", bl.Error)
		}
	}
	for _, cc := range r.ConstraintChecks {
		mark := "OK"
		if !cc.Satisfied {
			mark = "VIOLATION"
		}
		fmt.Fprintf(&b, "约束校验 [%s] %s@%s 要求 %s %s（实际 %s）\n", mark, cc.Owner, cc.Version, cc.Repo, cc.Require, cc.Actual)
	}
	for _, cc := range r.ConfirmationChecks {
		if cc.Confirmed {
			fmt.Fprintf(&b, "确认 OK: %s 确认 %s@%s（%s）\n", cc.AffectedRepo, cc.ForUpstream, cc.ForVersion, cc.ConfirmedBy)
		} else {
			fmt.Fprintf(&b, "确认 PENDING: %s 未确认 %s@%s\n", cc.AffectedRepo, cc.ForUpstream, cc.ForVersion)
		}
	}
	for _, act := range r.Actions {
		fmt.Fprintf(&b, "  %02d %-12s %-9s %s\n", act.Seq, act.Kind, act.Status, act.Message)
	}
	for _, blk := range r.Blockers {
		fmt.Fprintf(&b, "阻塞 [%s] %s%s\n", blk.Code, blk.Message, evidenceSuffix(blk.Evidence))
	}
	if r.ArchivePath != "" {
		fmt.Fprintf(&b, "归档: %s\n", r.ArchivePath)
	}
	return b.String()
}

func evidenceSuffix(ev string) string {
	if ev == "" {
		return ""
	}
	return "（证据: " + ev + "）"
}

func subjectSuffix(s string) string {
	if s == "" {
		return ""
	}
	return " / " + s
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func shortChecksum(c string) string {
	c = strings.TrimPrefix(c, "sha256:")
	if len(c) <= 12 {
		return c
	}
	return c[:12] + "…"
}

func recHasBlocker(records []*RepoRecord, blk Blocker) []Blocker {
	for _, rec := range records {
		for _, b := range rec.Blockers {
			if b.Code == blk.Code && b.Repo == blk.Repo && b.Subject == blk.Subject {
				return rec.Blockers
			}
		}
	}
	return nil
}
