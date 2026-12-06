package main

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"changenotes/internal/domain"
	"changenotes/internal/service"
)

func runDeliveryAndWithdraw(svc *service.Service, c *checker, dataDir string) {
	fmt.Println("== 5. 人工摘要与已发布快照去重后投递 JSON 文件 ==")
	d1, err := svc.Deliver(release, "publisher-yu")
	c.check(err == nil, "首次投递成功", err)
	if d1 != nil {
		c.check(d1.Revision == 1, "投递修订号为 r1", d1.Revision)
		c.check(d1.ItemCount == 8, "去重后共 8 个说明项", d1.ItemCount)
		c.check(d1.Dedup.DuplicateEntriesRemoved == 5, "人工/快照重复项去掉 5 条", d1.Dedup.DuplicateEntriesRemoved)
		c.check(d1.Dedup.NewParagraphsFromInputs == 1, "快照独有段落入库 1 条", d1.Dedup.NewParagraphsFromInputs)
		keyCount := map[string]int{}
		for _, it := range d1.Items {
			keyCount[it.Key]++
		}
		dupKey := false
		for _, n := range keyCount {
			if n > 1 {
				dupKey = true
			}
		}
		c.check(!dupKey, "投递项 dedup_key 全部唯一")
		item := findItem(d1, "fix-notify-retry-loss")
		c.check(item != nil && equalStrings(item.Origins, []string{"recovered", "manual", "snapshot"}),
			"短信修复项合并 recovered+manual+snapshot 三个来源", item)
		if item != nil {
			c.check(hasItemSource(item, domain.SourceCommit, "C-2401") &&
				hasItemSource(item, domain.SourceIncident, "INC-2041"), "合并项保留提交与故障来源", item.Sources)
		}
		maint := findItem(d1, "ops-db-maintenance-1210")
		c.check(maint != nil && equalStrings(maint.Origins, []string{"snapshot"}),
			"快照独有的维护窗口说明保留", maint)
		c.check(!deliveryMentionsOld(d1), "r1 投递内容不含旧故障 INC-1001")
		raw, rerr := os.ReadFile(d1.FilePath)
		c.check(rerr == nil, "投递 JSON 文件已写入: "+d1.FilePath, rerr)
		c.check(strings.Contains(string(raw), `"release_version": "v2.4.0"`), "落盘文档属于 v2.4.0")
		c.check(!strings.Contains(string(raw), "INC-1001") &&
			!strings.Contains(string(raw), "支付回调重复入账"), "落盘 JSON 不含旧故障文本")
		fmt.Printf("  投递文件: %s (items=%d, duplicates_removed=%d)\n", d1.FilePath, d1.ItemCount, d1.Dedup.DuplicateEntriesRemoved)
		for _, it := range d1.Items {
			fmt.Printf("  #%02d [%-9s] %-28s origins=%s\n", it.Order, it.Section, it.Key, strings.Join(it.Origins, "+"))
		}
	}

	sum2, err := svc.ConflictSummary(release)
	c.check(err == nil, "投递调序后重新生成冲突摘要", err)
	if sum2 != nil {
		c.check(conflictStatus(sum2, "CF-2401-01") == "resolved", "重复事实冲突经去重合并解决")
		c.check(conflictStatus(sum2, "CF-2401-04") == "resolved", "顺序冲突经最后调序与审计解决")
		c.check(conflictStatus(sum2, "CF-2401-02") == "flagged", "状态不一致冲突保留 flagged 处理状态")
	}

	fmt.Println("== 6. 撤回事件只更新对应段落 ==")
	before, _ := svc.GetRelease(release)
	beforeStates := map[string]string{}
	if before != nil {
		for _, p := range before.Paragraphs {
			beforeStates[p.ID] = p.State
		}
	}
	wres, err := svc.Withdraw(service.WithdrawRequest{
		ReleaseVersion: release, TargetType: "paragraph", TargetID: "P-commit-C-2403",
		Reason: "令牌刷新修复说明需按撤回事件重写，先撤回该段落", Actor: "reviewer-chen",
	})
	c.check(err == nil, "撤回事件受理成功", err)
	if wres != nil {
		c.check(len(wres.Affected) == 1, "撤回仅影响 1 个段落", len(wres.Affected))
		c.check(wres.Affected[0].ID == "P-commit-C-2403" &&
			wres.Affected[0].State == domain.StateWithdrawn, "目标段落变为 withdrawn", wres.Affected[0])
		c.check(wres.Affected[0].WithdrawalID == wres.Withdrawal.ID, "段落关联撤回事件 ID")
	}
	after, _ := svc.GetRelease(release)
	changedOthers := []string{}
	withdrawHistory := 0
	if after != nil {
		withdrawnCount := 0
		for _, p := range after.Paragraphs {
			if p.State == domain.StateWithdrawn {
				withdrawnCount++
			}
			if p.ID != "P-commit-C-2403" && beforeStates[p.ID] != p.State {
				changedOthers = append(changedOthers, p.ID)
			}
			for _, h := range p.History {
				if h.Action == "withdraw" {
					withdrawHistory++
				}
			}
		}
		c.check(withdrawnCount == 1, "整个发布仅有 1 个 withdrawn 段落", withdrawnCount)
		c.check(len(changedOthers) == 0, "其他段落处理状态均未被撤回事件改动", changedOthers)
		c.check(withdrawHistory == 1, "仅目标段落追加一条 withdraw 历史", withdrawHistory)
	}
	c.check(len(svc.ListWithdrawals()) == 1, "撤回记录留存 1 条")

	fmt.Println("== 7. 撤回后重新投递（修订 r2），旧事实不复活 ==")
	d2, err := svc.Deliver(release, "publisher-yu")
	c.check(err == nil, "撤回后再次投递成功", err)
	if d2 != nil {
		c.check(d2.Revision == 2, "修订号递增为 r2", d2.Revision)
		c.check(d2.ItemCount == 7, "r2 公告为 7 个说明项", d2.ItemCount)
		c.check(findItem(d2, "fix-auth-token-singleflight") == nil, "被撤回的令牌修复移出公告")
		c.check(containsString(d2.WithdrawnParagraphIDs, "P-commit-C-2403"), "投递记录保留撤回段落 ID")
		onDisk := readDeliveryFile(c, d2.FilePath)
		c.check(onDisk != nil && onDisk.Revision == 2 && onDisk.ItemCount == 7, "磁盘 JSON 文件更新为 r2")
	}
	after2, _ := svc.GetRelease(release)
	keyCount := 0
	if after2 != nil {
		for _, p := range after2.Paragraphs {
			if p.DedupKey == "fix-auth-token-singleflight" {
				keyCount++
			}
		}
	}
	c.check(keyCount == 1, "撤回事实未被摘要/快照重建为新段落", keyCount)
}

func runRollbackRevocation(svc *service.Service, c *checker) {
	fmt.Println("== 8. 回滚事件撤销：相关说明重新审查，失败记录/状态/来源保留 ==")
	detail, err := svc.RevokeRollback("RB-2041", "C-2401 修复已验证，撤销回滚并恢复批量调度", "security-wang")
	c.check(err == nil, "回滚撤销受理成功", err)
	if detail != nil {
		c.check(detail.Rollback.Status == domain.RollbackRevoked, "回滚状态变为 revoked", detail.Rollback.Status)
		c.check(detail.Rollback.RevokedAt != "" && detail.Rollback.RevokeReason != "", "撤销时间与理由留存")
		lastTL := detail.Rollback.Timeline[len(detail.Rollback.Timeline)-1]
		c.check(lastTL.Action == "revoked", "回滚时间线追加 revoked 事件", lastTL)
		ids := paragraphIDs(detail.AffectedParagraphs)
		sort.Strings(ids)
		want := []string{"P-commit-C-2400", "P-incident-INC-2041", "P-rollback-RB-2041"}
		c.check(equalStrings(ids, want), "相关说明恰好 3 段（回滚/触发故障/被回滚提交）", ids)
		rereviewOK := true
		for _, p := range detail.AffectedParagraphs {
			if p.State != domain.StateRereview || len(p.History) == 0 ||
				p.History[len(p.History)-1].Action != "rollback_revoked_rereview" {
				rereviewOK = false
			}
		}
		c.check(rereviewOK, "3 段说明均进入 rereview 并保留审查历史")
		c.check(detail.FailureRecord != nil && detail.FailureRecord.ID == "INC-2041" &&
			detail.FailureRecord.Status == "resolved", "失败记录 INC-2041 保留且处理状态可读", detail.FailureRecord)
		srcKeys := []string{}
		for _, ref := range detail.RetainedSources {
			srcKeys = append(srcKeys, ref.Kind+":"+ref.ID)
		}
		c.check(equalStrings(srcKeys, []string{"rollback:RB-2041", "incident:INC-2041", "commit:C-2400"}),
			"回滚/故障/提交三类来源全部保留", srcKeys)
	}
	view, _ := svc.GetRelease(release)
	if view != nil {
		c.check(paragraphState(view, "P-commit-C-2401") == domain.StateApproved, "无关修复段落 C-2401 仍为 approved")
		c.check(paragraphState(view, "P-commit-C-2403") == domain.StateWithdrawn, "此前撤回段落状态不受回滚撤销影响")
	}
	if _, err := svc.RevokeRollback("RB-2041", "重复撤销", "security-wang"); err != nil {
		c.check(true, "重复撤销返回冲突")
	} else {
		c.check(false, "重复撤销应被拒绝")
	}
	inc, err := svc.GetIncident("INC-2041")
	c.check(err == nil && inc != nil && inc.Title == "短信通知批量延迟与重试丢失", "故障记录仍可查询")
	oldInc, err := svc.GetIncident("INC-1001")
	c.check(err == nil && oldInc != nil, "旧故障记录在库中永久保留（只是不进入新公告）")

	fmt.Println("== 9. 重新审查通过并投递修订 r3 ==")
	for _, id := range []string{"P-rollback-RB-2041", "P-incident-INC-2041", "P-commit-C-2400"} {
		_, err := svc.ReviewParagraph(release, id, "approve", "reviewer-lead", "撤销回滚后事实链复核通过")
		c.check(err == nil, "重新审查通过 "+id, err)
	}
	d3, err := svc.Deliver(release, "publisher-yu")
	c.check(err == nil, "复核后投递 r3 成功", err)
	if d3 != nil {
		c.check(d3.Revision == 3 && d3.ItemCount == 7, "r3 修订号与项数正确", d3.Revision, d3.ItemCount)
		rbItem := findItem(d3, "rollback:RB-2041")
		c.check(rbItem != nil && rbItem.SourceStatus == "revoked", "回滚段落反映撤销状态", rbItem)
		raw, _ := os.ReadFile(d3.FilePath)
		text := string(raw)
		c.check(strings.Contains(text, "INC-2041") && strings.Contains(text, "RB-2041") &&
			strings.Contains(text, "ops-db-maintenance-1210"), "最终 JSON 保留当前故障/回滚/快照来源")
		c.check(!strings.Contains(text, "INC-1001") && !strings.Contains(text, "支付回调重复入账") &&
			!strings.Contains(text, "C-1901"), "最终公告绝不携带旧故障")
		finalDoc := readDeliveryFile(c, d3.FilePath)
		c.check(finalDoc != nil && finalDoc.Revision == 3, "交付 JSON 文件即最终 r3 文档")
		fmt.Printf("  最终投递文件: %s\n", d3.FilePath)
	}
}

func findItem(d *domain.Delivery, key string) *domain.NoteItem {
	for i := range d.Items {
		if d.Items[i].Key == key {
			return &d.Items[i]
		}
	}
	return nil
}

func hasItemSource(it *domain.NoteItem, kind, id string) bool {
	for _, ref := range it.Sources {
		if ref.Kind == kind && ref.ID == id {
			return true
		}
	}
	return false
}

func deliveryMentionsOld(d *domain.Delivery) bool {
	for _, it := range d.Items {
		for _, ref := range it.Sources {
			if ref.ID == "INC-1001" || ref.ID == "C-1901" || ref.ID == "RB-1001" {
				return true
			}
		}
		if strings.Contains(it.Text, "INC-1001") || strings.Contains(it.Text, "支付回调重复入账") {
			return true
		}
	}
	return false
}

func paragraphState(v *service.ReleaseView, id string) string {
	for _, p := range v.Paragraphs {
		if p.ID == id {
			return p.State
		}
	}
	return ""
}
