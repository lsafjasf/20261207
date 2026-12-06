package mock

import (
	"fmt"
	"time"

	"memorymerge/internal/memory"
)

// phaseDeleteAndReplay deletes the mobile session and replays the whole
// narrative again. Active sessions must be idempotent no-ops; the deleted
// session must be rejected and audited.
func (e *engine) phaseDeleteAndReplay() {
	e.vc.Advance(time.Minute)
	deleted, err := e.svc.DeleteSession("sess-mobile-04")
	e.check("delete-session", "删除移动端会话并写入墓碑与历史",
		err == nil && deleted != nil && deleted.Status == memory.SessionDeleted && deleted.DeletedAt != nil,
		fmt.Sprintf("err=%v", err))

	snap, err := e.svc.CreateSnapshot("03-after-session-delete")
	e.check("snapshot-after-delete", "删除会话后快照仍为 17 条记忆投影",
		err == nil && snap != nil && len(snap.Refs) == 17, fmt.Sprintf("refs=%d err=%v", len(snap.Refs), err))

	idempotentEvents := 0
	activeItemCount := 0
	for _, in := range narrativeSessions() {
		e.vc.Advance(30 * time.Second)
		if in.SessionID != "sess-mobile-04" {
			activeItemCount += len(in.Items)
		}
		res, err := e.svc.IngestSession(in)
		if in.SessionID == "sess-mobile-04" {
			e.checkErr("replay-deleted-session", "已删除会话的重复回放被拒绝并记录失败",
				err, memory.CodeSessionDeleted)
			continue
		}
		if err != nil {
			e.check("replay-"+in.SessionID, "重复回放活跃会话 "+in.SessionID, false, err.Error())
			continue
		}
		idem := 0
		for _, d := range res.Deduped {
			if d.Idempotent {
				idem++
			}
		}
		idempotentEvents += idem
		e.check("replay-"+in.SessionID,
			"重复回放 "+in.SessionID+"：事件全部幂等、无新建、无条目失败",
			len(res.Created) == 0 && len(res.Rejected) == 0 && idem == len(in.Items),
			fmt.Sprintf("items=%d idempotent=%d created=%d rejected=%d", len(in.Items), idem, len(res.Created), len(res.Rejected)))
	}
	e.check("replay-total-idempotent", "活跃会话共 16 个事件全部幂等",
		idempotentEvents == activeItemCount && activeItemCount == 16,
		fmt.Sprintf("idempotent=%d activeItems=%d", idempotentEvents, activeItemCount))

	snap2, err := e.svc.CreateSnapshot("04-after-replay")
	e.check("snapshot-after-replay", "重复回放后快照仍为 17 条记忆投影",
		err == nil && snap2 != nil && len(snap2.Refs) == 17, fmt.Sprintf("refs=%d err=%v", len(snap2.Refs), err))
}
