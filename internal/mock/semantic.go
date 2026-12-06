package mock

import (
	"fmt"

	"memorymerge/internal/memory"
)

// phaseSemanticChecks asserts the business invariants that are not visible as
// individual operation results: dedup counts, type separation, ledger
// contents and final status distribution.
func (e *engine) phaseSemanticChecks() {
	// Cross-source repeated narration accumulated occurrences.
	expectOccurrences := map[string]int{
		"sess-alice-01/a1": 3, // a1 + b1(chat) + d2(mobile)
		"sess-alice-01/a2": 2, // a2 + b2
		"sess-alice-01/a3": 2, // a3 + b3
		"sess-work-03/c2":  2, // c2 + d3
	}
	for key, want := range expectOccurrences {
		sessionID, itemID := splitKey(key)
		id, err := e.idForItem(sessionID, itemID)
		if err != nil {
			e.check("occ-"+key, "去重累计次数 "+key, false, err.Error())
			continue
		}
		m, _ := e.svc.GetMemory(id)
		e.check("occ-"+key, "重复叙述按指纹去重并累计来源 "+key,
			m.Occurrences == want && len(m.Sources) == want,
			fmt.Sprintf("occurrences=%d sources=%d want=%d", m.Occurrences, len(m.Sources), want))
	}

	// Only the two untouched temporary tasks remain kind=task; f1 was
	// explicitly promoted and no other task was auto-upgraded.
	tasks := e.svc.ListMemories(memory.Filter{Kind: memory.KindTask})
	taskIDs := map[string]bool{}
	allTemporary := true
	for _, t := range tasks {
		taskIDs[t.ID] = true
		if !t.Temporary {
			allTemporary = false
		}
	}
	a3ID, _ := e.idForItem("sess-alice-01", "a3")
	c2ID, _ := e.idForItem("sess-work-03", "c2")
	f1ID, _ := e.idForItem("sess-notes-05", "f1")
	promoted, _ := e.svc.GetMemory(f1ID)
	e.check("type-separation", "临时任务不自动升级：仅剩 a3/c2 两条 task 且都带 temporary 标记",
		len(tasks) == 2 && taskIDs[a3ID] && taskIDs[c2ID] && allTemporary &&
			promoted.Kind == memory.KindPreference && !promoted.Temporary,
		fmt.Sprintf("taskCount=%d promotedKind=%s", len(tasks), promoted.Kind))

	// Failure ledger contents.
	failures := e.svc.ListFailures()
	codeCounts := map[string]int{}
	var emptyBad, kindBad, deletedReplay *memory.FailureRecord
	for i := range failures {
		f := &failures[i]
		codeCounts[f.Code]++
		switch f.ItemID {
		case "bad-empty":
			emptyBad = f
		case "bad-kind":
			kindBad = f
		}
		if f.Code == memory.CodeSessionDeleted && f.SessionID == "sess-mobile-04" {
			deletedReplay = f
		}
	}
	e.check("failures-ledger", "失败记录共 3 条：2 条 invalid_item + 1 条 session_deleted",
		len(failures) == 3 && codeCounts[memory.CodeInvalidInput] == 2 && codeCounts[memory.CodeSessionDeleted] == 1,
		fmt.Sprintf("total=%d codes=%v", len(failures), codeCounts))
	e.check("failures-detail", "失败记录可定位到具体条目与会话",
		emptyBad != nil && emptyBad.Detail["reason"] == "empty_text" &&
			kindBad != nil && kindBad.Detail["reason"] == "unknown_kind" &&
			deletedReplay != nil && deletedReplay.Detail["item_count"] == "4",
		fmt.Sprintf("empty=%v kind=%v deleted=%v", emptyBad != nil, kindBad != nil, deletedReplay != nil))

	// Operation ledger: 6 prepared, 5 applied, 1 canceled.
	ops := e.svc.ListOperations()
	opStatus := map[string]int{}
	for _, op := range ops {
		opStatus[op.Status]++
	}
	e.check("operations-ledger", "操作台账：6 个计划，5 个已应用，1 个已取消",
		len(ops) == 6 && opStatus[memory.OpStatusApplied] == 5 && opStatus[memory.OpStatusCanceled] == 1,
		fmt.Sprintf("total=%d status=%v", len(ops), opStatus))

	// History version ledger.
	hist := e.svc.ListHistory(0)
	typeCounts := map[string]int{}
	for _, h := range hist {
		typeCounts[h.Type]++
	}
	e.check("history-ledger", "历史版本/快照条目齐全（4 快照、17 新建、5 操作应用、1 取消、2 冲突开启、1 会话删除）",
		typeCounts["snapshot"] == 4 && typeCounts["memory_created"] == 17 &&
			typeCounts["operation_applied"] == 5 && typeCounts["operation_canceled"] == 1 &&
			typeCounts["conflict_opened"] == 2 && typeCounts["session_deleted"] == 1,
		fmt.Sprintf("types=%v total=%d", typeCounts, len(hist)))

	// Session registry: 7 sessions, exactly one deleted tombstone.
	sessions := e.svc.ListSessions()
	deleted := 0
	for _, s := range sessions {
		if s.Status == memory.SessionDeleted {
			deleted++
		}
	}
	e.check("sessions-ledger", "会话台账共 7 个，其中 1 个已删除墓碑",
		len(sessions) == 7 && deleted == 1, fmt.Sprintf("sessions=%d deleted=%d", len(sessions), deleted))

	// Final status distribution of the 17 memory records.
	st := e.svc.Stats()
	e.check("final-stats", "最终计数符合剧情预期（17 记忆 / 13 active / 0 开放冲突 / 2 临时）",
		st.Memories == 17 && st.Active == 13 && st.Conflicted == 0 && st.ConflictsOpen == 0 &&
			st.Temporary == 2 && st.LongTerm == 15 && st.DeletedSessions == 1 &&
			st.Failures == 3 && st.Snapshots == 4 && st.OperationsApplied == 5,
		fmt.Sprintf("stats=%+v", st))
}

// phaseDiskCrossChecks re-reads every JSON ledger from disk through a fresh
// service instance and verifies snapshot digests and failure counts.
func (e *engine) phaseDiskCrossChecks() {
	snapChecks, err := memory.VerifySnapshotLedger(e.report.DataDir)
	if err != nil {
		e.check("disk-snapshots", "从磁盘重载历史快照校验", false, err.Error())
	} else {
		allOK := true
		for _, c := range snapChecks {
			e.check("disk-"+c.ID, c.Name, c.OK, c.Detail)
			if !c.OK {
				allOK = false
			}
		}
		e.check("disk-snapshots-all", "磁盘上的历史快照摘要与最终状态全部核对通过", allOK,
			fmt.Sprintf("checks=%d", len(snapChecks)))
	}

	failChecks, _, err := memory.VerifyFailureLedger(e.report.DataDir, map[string]int{
		memory.CodeInvalidInput:   2,
		memory.CodeSessionDeleted: 1,
	})
	if err != nil {
		e.check("disk-failures", "从磁盘重载失败记录校验", false, err.Error())
	} else {
		allOK := true
		for _, c := range failChecks {
			e.check("disk-"+c.ID, c.Name, c.OK, c.Detail)
			if !c.OK {
				allOK = false
			}
		}
		e.check("disk-failures-all", "磁盘上的失败记录数量与预期一致", allOK,
			fmt.Sprintf("checks=%d", len(failChecks)))
	}

	fresh, err := memory.New(memory.Config{DataDir: e.report.DataDir})
	if err != nil {
		e.check("disk-reload", "新进程视角重载数据目录", false, err.Error())
		return
	}
	st := fresh.Stats()
	e.check("disk-reload", "重启式重载后记忆/失败/快照计数一致",
		st.Memories == 17 && st.Failures == 3 && st.Snapshots == 4 && st.OperationsApplied == 5,
		fmt.Sprintf("memories=%d failures=%d snapshots=%d opsApplied=%d", st.Memories, st.Failures, st.Snapshots, st.OperationsApplied))
}

func splitKey(key string) (sessionID, itemID string) {
	for i := 0; i < len(key); i++ {
		if key[i] == '/' {
			return key[:i], key[i+1:]
		}
	}
	return key, ""
}
