// Package mock contains the deterministic local replay scenario for the
// memory-merge service. The narrative deliberately mixes facts, preferences
// and temporary tasks, repeats narration across sources, raises two value
// conflicts, exercises staged split/merge/promote/conflict operations and
// finally replays a deleted session whose re-contribution must fail.
package mock

import (
	"time"

	"memorymerge/internal/memory"
)

const scenarioName = "memory-merge-narrative-v1"

func cst(y int, mo time.Month, d, h, mi int) time.Time {
	return time.Date(y, mo, d, h, mi, 0, 0, time.FixedZone("Asia/Shanghai", 8*60*60))
}

// badSession contains malformed summaries that must become failure records
// without poisoning the rest of the replay. It is ingested once and is not
// part of the repeated narration phase.
func badSession() memory.SessionInput {
	return memory.SessionInput{
		SessionID:   "sess-bad-00",
		Source:      "import-script",
		Label:       "异常导入批次",
		GeneratedAt: cst(2026, time.November, 30, 20, 0),
		Items: []memory.SummaryItem{
			{ItemID: "bad-empty", Kind: memory.KindFact, Text: "   ", EventAt: cst(2026, time.November, 30, 19, 50)},
			{ItemID: "bad-kind", Kind: memory.Kind("rumor"), Text: "一条类型无法识别的摘要", EventAt: cst(2026, time.November, 30, 19, 55)},
		},
	}
}

// narrativeSessions is the main repeated narration. The same slice is fed
// twice: once during the merge phase and once after session deletion, where
// every active-session event must be idempotent and the deleted session must
// be rejected.
func narrativeSessions() []memory.SessionInput {
	return []memory.SessionInput{
		{
			SessionID:   "sess-alice-01",
			Source:      "codex-cli",
			Label:       "Alice 的 Codex 会话",
			GeneratedAt: cst(2026, time.December, 1, 9, 0),
			Items: []memory.SummaryItem{
				{ItemID: "a1", Kind: memory.KindFact, Topic: "go-toolchain", Value: "go1.24",
					Text: "用户的项目仓库以 Go 1.24 为目标版本", EventAt: cst(2026, time.December, 1, 8, 50)},
				{ItemID: "a2", Kind: memory.KindPreference, Topic: "go-deps", Value: "stdlib-only",
					Text: "用户要求 Go 服务只使用标准库，不引入第三方依赖", EventAt: cst(2026, time.December, 1, 8, 52)},
				{ItemID: "a3", Kind: memory.KindTask, Topic: "memory-service",
					Text:    "完成记忆合并服务的 JSON 文件持久化与原子写",
					EventAt: cst(2026, time.December, 1, 8, 55), DueAt: due(cst(2026, time.December, 8, 18, 0))},
				{ItemID: "a4", Kind: memory.KindFact, Topic: "naming", Value: "memoryd",
					Text: "用户习惯把常驻服务命令命名为 memoryd", EventAt: cst(2026, time.December, 1, 8, 56)},
				{ItemID: "a5", Kind: memory.KindPreference, Topic: "test-command", Value: "make-verify",
					Text: "用户习惯用 make verify 一键完成格式化、测试与回放", EventAt: cst(2026, time.December, 1, 8, 58)},
			},
		},
		{
			// Verbatim re-narration of S1 statements from another source and
			// a later time: content fingerprint dedup must merge occurrences.
			SessionID:   "sess-alice-02",
			Source:      "chat",
			Label:       "Alice 的聊天摘要",
			GeneratedAt: cst(2026, time.December, 2, 10, 30),
			Items: []memory.SummaryItem{
				{ItemID: "b1", Kind: memory.KindFact, Topic: "go-toolchain", Value: "go1.24",
					Text: "用户的项目仓库以 Go 1.24 为目标版本", EventAt: cst(2026, time.December, 1, 8, 50)},
				{ItemID: "b2", Kind: memory.KindPreference, Topic: "go-deps", Value: "stdlib-only",
					Text: "用户要求 Go 服务只使用标准库，不引入第三方依赖", EventAt: cst(2026, time.December, 1, 8, 52)},
				{ItemID: "b3", Kind: memory.KindTask, Topic: "memory-service",
					Text:    "完成记忆合并服务的 JSON 文件持久化与原子写",
					EventAt: cst(2026, time.December, 1, 8, 55), DueAt: due(cst(2026, time.December, 8, 18, 0))},
			},
		},
		{
			SessionID:   "sess-work-03",
			Source:      "vscode",
			Label:       "工作区会话",
			GeneratedAt: cst(2026, time.December, 3, 14, 0),
			Items: []memory.SummaryItem{
				{ItemID: "c1", Kind: memory.KindPreference, Topic: "editor", Value: "neovim",
					Text: "用户首选编辑器是 Neovim，使用 Lua 自定义配置", EventAt: cst(2026, time.December, 3, 13, 50)},
				{ItemID: "c2", Kind: memory.KindTask, Topic: "replay-check",
					Text:    "核对 mock 回放里的失败记录与历史快照",
					EventAt: cst(2026, time.December, 3, 13, 55), DueAt: due(cst(2026, time.December, 4, 18, 0))},
				{ItemID: "c3", Kind: memory.KindFact, Topic: "service-bundle",
					Text:    "记忆合并服务同时提供 HTTP API 与命令行回放，冲突和历史版本全部写入 JSON 文件",
					EventAt: cst(2026, time.December, 3, 13, 58)},
			},
		},
		{
			// This session is deleted after its contributions are merged;
			// replaying it afterwards must be rejected.
			SessionID:   "sess-mobile-04",
			Source:      "mobile",
			Label:       "移动端会话（随后删除）",
			GeneratedAt: cst(2026, time.December, 4, 9, 0),
			Items: []memory.SummaryItem{
				{ItemID: "d1", Kind: memory.KindPreference, Topic: "editor", Value: "vscode",
					Text: "用户现在首选编辑器是 VS Code，已改用远程容器开发", EventAt: cst(2026, time.December, 4, 8, 40)},
				{ItemID: "d2", Kind: memory.KindFact, Topic: "go-toolchain", Value: "go1.24",
					Text: "用户的项目仓库以 Go 1.24 为目标版本", EventAt: cst(2026, time.December, 1, 8, 50)},
				{ItemID: "d3", Kind: memory.KindTask, Topic: "replay-check",
					Text:    "核对 mock 回放里的失败记录与历史快照",
					EventAt: cst(2026, time.December, 3, 13, 55), DueAt: due(cst(2026, time.December, 4, 18, 0))},
				{ItemID: "d4", Kind: memory.KindPreference, Topic: "test-command", Value: "go-test",
					Text: "验证应该直接运行 go test ./...，不要依赖 Makefile", EventAt: cst(2026, time.December, 4, 8, 50)},
			},
		},
		{
			SessionID:   "sess-notes-05",
			Source:      "notes",
			Label:       "笔记摘录",
			GeneratedAt: cst(2026, time.December, 5, 11, 0),
			Items: []memory.SummaryItem{
				{ItemID: "e1", Kind: memory.KindFact, Topic: "go-toolchain", Value: "go1.24",
					Text: "go.mod 里声明的 Go 版本是 1.24", EventAt: cst(2026, time.December, 5, 10, 50)},
				{ItemID: "e2", Kind: memory.KindFact, Topic: "go-toolchain", Value: "go1.24",
					Text: "这套服务要求用 Go 1.24 标准库构建", EventAt: cst(2026, time.December, 5, 10, 55)},
				{ItemID: "f1", Kind: memory.KindTask, Topic: "memory-rules",
					Text:    "用户临时提到：长期记忆必须区分事实、偏好和临时任务，临时上下文不能自动升级为长期事实",
					EventAt: cst(2026, time.December, 5, 10, 58)},
			},
		},
		{
			SessionID:   "sess-slack-06",
			Source:      "slack",
			Label:       "频道讨论",
			GeneratedAt: cst(2026, time.December, 6, 16, 0),
			Items: []memory.SummaryItem{
				{ItemID: "g1", Kind: memory.KindFact, Topic: "snapshot", Value: "json-history",
					Text: "历史快照按记忆集合生成摘要并写入 history.json", EventAt: cst(2026, time.December, 6, 15, 40)},
				{ItemID: "g2", Kind: memory.KindPreference, Topic: "replay-style", Value: "deterministic",
					Text: "本地 mock 回放必须使用固定时间和确定性数据，可重复执行", EventAt: cst(2026, time.December, 6, 15, 45)},
			},
		},
	}
}

func due(t time.Time) *time.Time { return &t }
