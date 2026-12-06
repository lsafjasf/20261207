// Package workflow 串联截图生成、区域指纹比较、提示状态流转与人工决策。
package workflow

import (
	"log"

	"visualhintwatch/internal/compare"
	"visualhintwatch/internal/hints"
	"visualhintwatch/internal/mock"
	"visualhintwatch/internal/review"
)

// Result 汇总一次演示运行的全部产物。
type Result struct {
	Report review.ScanReport
	Store  *hints.Store
}

// RunDemo 执行完整演练并返回报告与提示存储。
func RunDemo() Result {
	scene := mock.DefaultScene()
	engine := compare.NewEngine(scene)
	report := engine.Run()

	svc := hints.NewMockDescriptionService("hint-cta-primary")
	store := hints.NewStore(scene.PageID, scene.BaselineVersion, scene.UpdatedVersion, svc)
	hints.SeedHints(store, scene.BaselineVersion)

	// 颜色或结构任一变化即判定对应提示失真，与整体相似度无关。
	for _, r := range report.Regions {
		if r.Changed {
			store.MarkStale(r.RegionID, r.Kind)
		}
	}

	applyDemoDecisions(store)
	return Result{Report: report, Store: store}
}

// applyDemoDecisions 复现四条人工复核动作，
// 其中 cta 按钮的更新由 mock 服务注入故障，验证失败保留旧提示。
func applyDemoDecisions(store *hints.Store) {
	const actor = "demo-reviewer"

	if _, err := store.Ignore(hints.RoleReviewer, hints.IgnoreRequest{
		HintID: "hint-status-badge",
		Actor:  actor,
		Reason: "状态徽标由绿色变为红色是本次演练注入的真实状态变化，旧说明声称‘服务正常’已失真；团队确认该提示按忽略处理并留档理由。",
	}); err != nil {
		log.Printf("ignore status-badge: %v", err)
	}

	if _, err := store.Ignore(hints.RoleReviewer, hints.IgnoreRequest{
		HintID: "hint-feature-card",
		Actor:  actor,
		Reason: "特性卡片内部图标/标题行存在 4px 级布局漂移，但区域结构与文案构成未发生语义变化，旧说明的定位描述仍然准确，人工确认忽略。",
	}); err != nil {
		log.Printf("ignore feature-card: %v", err)
	}

	if _, err := store.Update(hints.RoleReviewer, hints.UpdateRequest{
		HintID:         "hint-hero-title",
		Actor:          actor,
		NewDescription: "Hero 区主标题为深色大号「VISUAL HINT WATCH」；v2 截图中标题整体下移约 8px，下方灰色副标题条移动并加宽至约 448px，短说明条同步加宽，所有文字仍左对齐于 48px 内容边距。",
	}); err != nil {
		log.Printf("update hero-title: %v", err)
	}

	if _, err := store.Update(hints.RoleReviewer, hints.UpdateRequest{
		HintID:         "hint-cta-primary",
		Actor:          actor,
		NewDescription: "主操作按钮在 v2 中改为青绿色（#0D9488）实心圆角按钮，位置相对旧版右移 8px、下移 8px，尺寸约 192×52，白色「GET STARTED」文字居中。",
	}); err != nil {
		log.Printf("update cta-primary: %v", err)
	}
}
