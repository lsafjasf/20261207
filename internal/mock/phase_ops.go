package mock

import (
	"fmt"
	"time"

	"memorymerge/internal/memory"
)

// phaseOperations drives the stepwise-confirmed operation service. Every
// operation goes through prepare -> (token checks) -> confirm.
func (e *engine) phaseOperations() {
	e.vc.Advance(2 * time.Minute)

	// A valid but unwanted merge proposal is prepared and then canceled.
	a3ID, err := e.idForItem("sess-alice-01", "a3")
	if err != nil {
		e.check("op-cancel-stray", "定位临时任务 a3", false, err.Error())
	}
	c2ID, err := e.idForItem("sess-work-03", "c2")
	if err != nil {
		e.check("op-cancel-stray", "定位临时任务 c2", false, err.Error())
	}
	if a3ID != "" && c2ID != "" {
		stray, perr := e.svc.PrepareOperation(memory.OperationRequest{
			Type: memory.OpMerge, MemoryIDs: []string{a3ID, c2ID}, Actor: "replay",
		})
		if perr != nil {
			e.check("op-cancel-stray", "准备无关合并提案", false, perr.Error())
		} else {
			e.check("op-cancel-stray", "合并提案进入 pending 并携带令牌",
				stray.Status == memory.OpStatusPending && stray.Token != "" && len(stray.Preview.Lines) >= 2,
				fmt.Sprintf("op=%s token=%s", stray.ID, stray.Token))
			canceled, cerr := e.svc.CancelOperation(stray.ID)
			e.check("op-cancel-stray", "提案可取消且不产生改动",
				cerr == nil && canceled.Status == memory.OpStatusCanceled,
				fmt.Sprintf("status=%s err=%v", canceled.Status, cerr))
		}
	}

	// Merge the two same-topic go-toolchain notes with a canonical text.
	e1ID, _ := e.idForItem("sess-notes-05", "e1")
	e2ID, _ := e.idForItem("sess-notes-05", "e2")
	mergePlan, err := e.svc.PrepareOperation(memory.OperationRequest{
		Type:          memory.OpMerge,
		MemoryIDs:     []string{e1ID, e2ID},
		CanonicalText: "项目使用 Go 1.24：go.mod 声明 go 1.24，服务仅用 Go 标准库构建",
		Actor:         "operator-alice",
	})
	if err != nil {
		e.check("op-merge", "准备合并 go-version 两条笔记", false, err.Error())
	} else {
		e.check("op-merge", "合并预览列出两条同类型记忆", len(mergePlan.Preview.AffectedIDs) == 2, mergePlan.Preview.Title)
		_, badTokenErr := e.svc.ConfirmOperation(mergePlan.ID, "wrong-token")
		e.checkErr("op-merge-bad-token", "错误确认令牌被拒绝", badTokenErr, memory.CodeBadToken)
		if got, gerr := e.svc.GetOperation(mergePlan.ID); gerr == nil {
			e.check("op-merge-still-pending", "令牌错误后计划仍为 pending",
				got.Status == memory.OpStatusPending, "status="+got.Status)
		}
		applied, cerr := e.svc.ConfirmOperation(mergePlan.ID, mergePlan.Token)
		if cerr != nil {
			e.check("op-merge-confirm", "正确令牌确认合并", false, cerr.Error())
		} else {
			e.check("op-merge-confirm", "合并已应用且规范记忆为 e1",
				applied.Status == memory.OpStatusApplied && applied.Result.CanonicalID == e1ID &&
					len(applied.Result.AffectedIDs) == 2, applied.Result.Detail)
		}
		again, rerr := e.svc.ConfirmOperation(mergePlan.ID, mergePlan.Token)
		e.check("op-merge-idempotent", "重复确认幂等返回同一结果",
			rerr == nil && again.Status == memory.OpStatusApplied && again.Result.CanonicalID == e1ID,
			fmt.Sprintf("err=%v", rerr))
		if canonical, gerr := e.svc.GetMemory(e1ID); gerr == nil {
			other, _ := e.svc.GetMemory(e2ID)
			e.check("op-merge-effects", "规范文本/指纹更新，e2 标记 merged",
				canonical.Text == "项目使用 Go 1.24：go.mod 声明 go 1.24，服务仅用 Go 标准库构建" &&
					canonical.Occurrences == 2 && len(canonical.Sources) == 2 &&
					other.Status == memory.StatusMerged && other.MergedInto == e1ID,
				fmt.Sprintf("canonical occ=%d sources=%d; e2 status=%s", canonical.Occurrences, len(canonical.Sources), other.Status))
		}
	}

	// Split the bundled service-surface fact into two precise facts.
	c3ID, _ := e.idForItem("sess-work-03", "c3")
	splitPlan, err := e.svc.PrepareOperation(memory.OperationRequest{
		Type:     memory.OpSplit,
		MemoryID: c3ID,
		Parts: []memory.SplitPart{
			{Text: "记忆合并服务通过 net/http 暴露 HTTP API，覆盖导入、查询、冲突与操作接口", Kind: memory.KindFact, Topic: "service-surface"},
			{Text: "冲突摘要与历史版本以 JSON 文件记录，重启后可重载并核对快照", Kind: memory.KindFact, Topic: "persistence"},
		},
		Actor: "operator-alice",
	})
	if err != nil {
		e.check("op-split", "准备拆分捆绑摘要", false, err.Error())
	} else {
		applied, cerr := e.svc.ConfirmOperation(splitPlan.ID, splitPlan.Token)
		if cerr != nil {
			e.check("op-split-confirm", "确认拆分", false, cerr.Error())
		} else {
			e.check("op-split-confirm", "拆分产出两条新记忆", len(applied.Result.NewIDs) == 2, applied.Result.Detail)
			src, _ := e.svc.GetMemory(c3ID)
			ok := src.Status == memory.StatusSplit && len(src.SplitInto) == 2 && src.Version == 2
			for _, nid := range applied.Result.NewIDs {
				nm, _ := e.svc.GetMemory(nid)
				if nm == nil || nm.Status != memory.StatusActive || nm.Kind != memory.KindFact {
					ok = false
				}
			}
			e.check("op-split-effects", "原记忆标记 split，两个片段均为 active fact", ok,
				fmt.Sprintf("source status=%s splitInto=%v", src.Status, src.SplitInto))
		}
	}

	// Explicit promotion of a temporary task into a long-term preference.
	f1ID, _ := e.idForItem("sess-notes-05", "f1")
	promoPlan, err := e.svc.PrepareOperation(memory.OperationRequest{
		Type:          memory.OpPromote,
		MemoryID:      f1ID,
		TargetKind:    memory.KindPreference,
		CanonicalText: "长期记忆必须严格区分事实、偏好与临时任务；临时上下文不得自动升级为长期事实",
		Actor:         "operator-alice",
	})
	if err != nil {
		e.check("op-promote", "准备临时任务提升", false, err.Error())
	} else {
		before, _ := e.svc.GetMemory(f1ID)
		e.check("op-promote-not-automatic", "确认前任务仍是 temporary task",
			before.Kind == memory.KindTask && before.Temporary,
			fmt.Sprintf("kind=%s temporary=%v", before.Kind, before.Temporary))
		applied, cerr := e.svc.ConfirmOperation(promoPlan.ID, promoPlan.Token)
		if cerr != nil {
			e.check("op-promote-confirm", "确认提升", false, cerr.Error())
		} else {
			after, _ := e.svc.GetMemory(f1ID)
			e.check("op-promote-effects", "确认后变为长期 preference 并记录操作来源",
				after.Kind == memory.KindPreference && !after.Temporary && after.PromotedBy == promoPlan.ID &&
					after.Text == "长期记忆必须严格区分事实、偏好与临时任务；临时上下文不得自动升级为长期事实" &&
					applied.Result.CanonicalID == f1ID,
				fmt.Sprintf("kind=%s temporary=%v promotedBy=%s", after.Kind, after.Temporary, after.PromotedBy))
		}
	}

	// Conflict 1: editor Neovim vs VS Code -> accept the newer candidate.
	e.resolveConflict("editor", memory.ResolutionAcceptCandidate, "operator-alice")
	// Conflict 2: test command make verify vs go test -> keep current.
	e.resolveConflict("test-command", memory.ResolutionKeepCurrent, "operator-alice")

	// Validation guards: cross-kind merge and under-specified split.
	a1ID, _ := e.idForItem("sess-alice-01", "a1")
	a2ID, _ := e.idForItem("sess-alice-01", "a2")
	e.checkErr("guard-cross-kind-merge", "跨类型合并被拒绝",
		mustPrepare(e.svc, memory.OperationRequest{Type: memory.OpMerge, MemoryIDs: []string{a1ID, a2ID}}),
		memory.CodeKindMismatch)
	g1ID, _ := e.idForItem("sess-slack-06", "g1")
	e.checkErr("guard-split-parts", "拆分片段不足被拒绝",
		mustPrepare(e.svc, memory.OperationRequest{Type: memory.OpSplit, MemoryID: g1ID, Parts: []memory.SplitPart{{Text: "只有一个片段"}}}),
		memory.CodeInvalidInput)

	snap, err := e.svc.CreateSnapshot("02-after-operations")
	e.check("snapshot-after-ops", "操作后历史快照已写入（17 条记忆投影）",
		err == nil && snap != nil && len(snap.Refs) == 17, fmt.Sprintf("refs=%d err=%v", len(snap.Refs), err))
}

func (e *engine) resolveConflict(topic, resolution, actor string) {
	c := e.conflictByTopic(topic)
	if c == nil {
		e.check("conflict-"+topic, "找到主题 "+topic+" 的开放冲突", false, "conflict missing")
		return
	}
	plan, err := e.svc.PrepareOperation(memory.OperationRequest{
		Type: memory.OpResolveConflict, ConflictID: c.ID, Resolution: resolution, Actor: actor,
	})
	if err != nil {
		e.check("conflict-"+topic, "准备冲突裁决 "+c.ID, false, err.Error())
		return
	}
	applied, cerr := e.svc.ConfirmOperation(plan.ID, plan.Token)
	if cerr != nil {
		e.check("conflict-"+topic, "确认冲突裁决", false, cerr.Error())
		return
	}
	updated := e.conflictByTopic(topic)
	ok := updated != nil && updated.Status == "resolved" && updated.Resolution == resolution &&
		updated.OperationID == plan.ID && applied.Result.ConflictID == c.ID
	if topic == "editor" {
		d1ID, _ := e.idForItem("sess-mobile-04", "d1")
		c1ID, _ := e.idForItem("sess-work-03", "c1")
		d1, _ := e.svc.GetMemory(d1ID)
		c1, _ := e.svc.GetMemory(c1ID)
		ok = ok && updated.CanonicalID == d1ID && d1.Status == memory.StatusActive &&
			c1.Status == memory.StatusSuperseded && c1.SupersededBy == d1ID
		e.check("conflict-editor-accept", "编辑器冲突接受 VS Code 候选，Neovim 现行被取代", ok,
			fmt.Sprintf("resolution=%s canonical=%s d1=%s c1=%s->%s", updated.Resolution, updated.CanonicalID, d1.Status, c1.Status, c1.SupersededBy))
		return
	}
	a5ID, _ := e.idForItem("sess-alice-01", "a5")
	d4ID, _ := e.idForItem("sess-mobile-04", "d4")
	a5, _ := e.svc.GetMemory(a5ID)
	d4, _ := e.svc.GetMemory(d4ID)
	ok = ok && updated.CanonicalID == a5ID && a5.Status == memory.StatusActive &&
		d4.Status == memory.StatusSuperseded && d4.SupersededBy == a5ID
	e.check("conflict-test-keep", "测试命令冲突保留 make verify 现行，go test 候选作废", ok,
		fmt.Sprintf("resolution=%s canonical=%s a5=%s d4=%s", updated.Resolution, updated.CanonicalID, a5.Status, d4.Status))
}

func mustPrepare(svc *memory.Service, req memory.OperationRequest) error {
	_, err := svc.PrepareOperation(req)
	return err
}
