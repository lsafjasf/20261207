package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"changenotes/internal/domain"
	"changenotes/internal/service"
)

const release = "v2.4.0"

func runScenario(svc *service.Service, c *checker, dataDir string) {
	fmt.Println("== 1. 从提交/故障/回滚记录恢复事实链 ==")
	rec, err := svc.Recover(release, "demo-bot")
	c.check(err == nil, "恢复事实链成功", err)
	if rec != nil {
		c.check(rec.SourceCounts["commits"] == 4, "按发布版本关联 4 条提交", rec.SourceCounts)
		c.check(rec.SourceCounts["incidents"] == 2, "按发布版本关联 2 条故障", rec.SourceCounts)
		c.check(rec.SourceCounts["rollbacks"] == 1, "按发布版本关联 1 条回滚", rec.SourceCounts)
		c.check(rec.Created == 7, "生成 7 个事实段落", rec.Created)
		c.check(containsString(rec.ExcludedOtherVersion, "incident:INC-1001@v1.9.0"),
			"旧版本故障 INC-1001 被排除在 v2.4.0 事实链之外", rec.ExcludedOtherVersion)
	}

	view, err := svc.GetRelease(release)
	c.check(err == nil, "读取发布说明视图成功", err)
	if view != nil {
		c.check(view.Stage == domain.StageRecovered, "流程阶段推进为 recovered", view.Stage)
		gotIDs := paragraphIDs(view.Paragraphs)
		wantDefault := []string{
			"P-commit-C-2402", "P-commit-C-2401", "P-commit-C-2403", "P-commit-C-2400",
			"P-incident-INC-2041", "P-incident-INC-2042", "P-rollback-RB-2041",
		}
		c.check(equalStrings(gotIDs, wantDefault), "默认顺序按栏目与时间确定性生成", gotIDs)
		leak := false
		for _, p := range view.Paragraphs {
			if p.ReleaseVersion != release || hasSource(p, domain.SourceIncident, "INC-1001") {
				leak = true
			}
		}
		c.check(!leak, "所有段落均归属 v2.4.0 且不引用旧故障 INC-1001")
	}

	fmt.Println("== 2. 从本地 mock 获得冲突摘要 ==")
	summary, err := svc.ConflictSummary(release)
	c.check(err == nil, "加载本地冲突 mock 成功", err)
	if summary != nil {
		c.check(summary.Source == "local-mock/conflicts/v1", "冲突摘要来源为本地 mock", summary.Source)
		c.check(summary.Total == 4, "冲突用例 4 条", summary.Total)
		c.check(summary.ByType["duplicate_fact"] == 1 && summary.ByType["old_incident_leak"] == 1 &&
			summary.ByType["status_mismatch"] == 1 && summary.ByType["order_conflict"] == 1,
			"冲突类型计数正确", summary.ByType)
		for _, item := range summary.Items {
			fmt.Printf("  - %s [%s/%s] %s -> %s\n", item.ID, item.Type, item.Status, item.Title, item.Resolution)
		}
		c.check(conflictStatus(summary, "CF-2401-03") == "resolved", "旧故障泄漏冲突经版本隔离判定已解决")
		c.check(conflictStatus(summary, "CF-2401-02") == "flagged", "状态不一致冲突保留标记并以故障记录为准")
	}

	fmt.Println("== 3. 进入复核并逐项确认 ==")
	view, err = svc.StartReview(release, "reviewer-lead")
	c.check(err == nil && view.Stage == domain.StageReviewing, "流程进入 reviewing", err)
	if view != nil {
		for _, p := range view.Paragraphs {
			_, err := svc.ReviewParagraph(release, p.ID, "approve", "reviewer-"+p.ID, "来源链完整，事实核对通过")
			c.check(err == nil, "复核通过 "+p.ID, err)
		}
	}

	fmt.Println("== 4. 流程中调整说明顺序 ==")
	customOrder := []string{
		"P-incident-INC-2041", "P-rollback-RB-2041", "P-commit-C-2401",
		"P-commit-C-2402", "P-commit-C-2403", "P-incident-INC-2042", "P-commit-C-2400",
	}
	view, err = svc.Reorder(release, customOrder, "operator-linche")
	c.check(err == nil, "调序请求成功", err)
	if view != nil {
		c.check(equalStrings(paragraphIDs(view.Paragraphs), customOrder), "段落顺序按请求调整并持久化", paragraphIDs(view.Paragraphs))
		c.check(view.Stage == domain.StageOrdered, "调序后阶段推进为 ordered", view.Stage)
	}
	audited := false
	for _, e := range svc.ListAudit() {
		if e.Action == "paragraphs_reordered" && e.ReleaseVersion == release {
			audited = true
		}
	}
	c.check(audited, "调序写入审计事件")

	runDeliveryAndWithdraw(svc, c, dataDir)
	runRollbackRevocation(svc, c)
}

func paragraphIDs(ps []*domain.Paragraph) []string {
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		out = append(out, p.ID)
	}
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func containsString(list []string, want string) bool {
	for _, v := range list {
		if strings.Contains(v, want) {
			return true
		}
	}
	return false
}

func hasSource(p *domain.Paragraph, kind, id string) bool {
	for _, ref := range p.SourceRefs {
		if ref.Kind == kind && ref.ID == id {
			return true
		}
	}
	return false
}

func conflictStatus(s *domain.ConflictSummary, id string) string {
	for _, it := range s.Items {
		if it.ID == id {
			return it.Status
		}
	}
	return ""
}

func readDeliveryFile(t *checker, path string) *domain.Delivery {
	data, err := os.ReadFile(path)
	t.check(err == nil, "投递 JSON 文件存在且可读: "+path, err)
	if err != nil {
		return nil
	}
	var d domain.Delivery
	if err := json.Unmarshal(data, &d); err != nil {
		t.check(false, "投递 JSON 可反序列化为 Delivery", err)
		return nil
	}
	t.check(true, "投递 JSON 可反序列化")
	return &d
}
