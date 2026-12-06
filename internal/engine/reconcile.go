package engine

import (
	"fmt"
	"time"

	"github.com/lsafjasf/20261207/internal/graph"
	"github.com/lsafjasf/20261207/internal/model"
	"github.com/lsafjasf/20261207/internal/store"
)

// reconcileEntry applies the policy for one graph hit and builds its diff
// entry. It mutates unlocked objects and the pending/lock aggregates.
func (e *Engine) reconcileEntry(
	st *store.State,
	hit graph.ImpactHit,
	pref *model.Preference,
	now time.Time,
	rep *model.ReconcileReport,
) model.DiffEntry {
	node := hit.Node
	entry := model.DiffEntry{
		ObjectID: node.ID, Kind: node.Kind, Label: node.Label,
		Depth: hit.Depth, GraphPath: append([]string(nil), hit.Path...),
	}
	obj := st.Objects[node.ID]
	if obj != nil {
		entry.OldContent = obj.Content
		entry.OldVersion = obj.ContentVersion
	}

	switch node.Kind {
	case "preference":
		content, _ := e.buildFor(st, node, pref)
		if obj != nil {
			obj.Content = content
			obj.ContentVersion = pref.Version
			obj.InputVersion = pref.Version
			obj.Status = "active"
			obj.UpdatedAt = now
		}
		entry.NewContent = content
		entry.NewVersion = pref.Version
		entry.Decision = model.DecisionUpdated
		entry.Reason = "纠正版本已写入偏好根节点"
		return entry

	case "digest", "delivery":
		entry.NewContent = entry.OldContent
		entry.NewVersion = entry.OldVersion
		entry.Decision = model.DecisionRetainedHistory
		entry.Reason = "已发送/已固化结果保留历史，不随偏好纠正自动改写"
		return entry
	}

	// Lease verification for every result-like object.
	if l := latestLock(st, node.ID); l != nil {
		lc := leaseCheck(st, l, now)
		entry.Lock = &lc
		rep.LeaseChecks = append(rep.LeaseChecks, lc)
		if lc.Active {
			entry.Decision = model.DecisionSkippedLocked
			entry.Reason = fmt.Sprintf(
				"有效资源租约（owner=%s，到期=%s），锁定结果保留旧值；差异范围仅作候选核对",
				lc.Owner, lc.ExpiresAt.Format("2006-01-02T15:04:05Z07:00"))
			if candidate, err := e.buildFor(st, node, pref); err == nil {
				entry.NewContent = candidate
				entry.NewVersion = entry.OldVersion + 1
				entry.CandidateNote = "候选新值（未应用，因租约有效）"
			} else {
				entry.CandidateNote = "候选重算失败: " + err.Error()
			}
			if obj != nil {
				obj.Status = "locked"
			}
			return entry
		}
	}

	// Unlocked: recompute from the corrected preference.
	content, err := e.buildFor(st, node, pref)
	if err != nil {
		item := upsertPending(st, node.ID, pref.Key, hit.Path, "偏好纠正后重算失败", err, now)
		entry.Decision = model.DecisionPending
		entry.Error = err.Error()
		entry.Reason = fmt.Sprintf("异常项已保留到待重算列表 %s（第 %d 次执行失败）", item.ID, item.Attempts)
		if obj != nil {
			obj.Status = "recompute_pending"
		}
		return entry
	}

	if obj == nil {
		entry.Decision = model.DecisionUpdated
		entry.NewContent = content
		return entry
	}
	if content == obj.Content {
		entry.NewContent = content
		entry.NewVersion = obj.ContentVersion
		entry.Decision = model.DecisionUnchanged
		entry.Reason = "重算结果与当前内容一致"
		obj.Status = "active"
		return entry
	}

	obj.Content = content
	obj.ContentVersion++
	obj.InputVersion = pref.Version
	obj.Status = "active"
	obj.UpdatedAt = now
	entry.NewContent = content
	entry.NewVersion = obj.ContentVersion
	entry.Decision = model.DecisionUpdated
	entry.Reason = "未锁定对象已按纠正后偏好更新"
	return entry
}

// upsertPending creates or reopens the pending item for a failed object and
// retains the failed execution record.
func upsertPending(
	st *store.State, objectID, prefKey string, path []string,
	reason string, cause error, now time.Time,
) *model.PendingItem {
	for i := range st.Pending {
		it := &st.Pending[i]
		if it.ObjectID == objectID && it.Status == model.PendingStatusOpen {
			it.Attempts++
			it.LastError = cause.Error()
			it.UpdatedAt = now
			it.Executions = append(it.Executions, model.Execution{
				Attempt: it.Attempts, At: now, OK: false, Error: cause.Error(),
			})
			return it
		}
	}
	item := model.PendingItem{
		ID: nextSeqID(st, "pq"), ObjectID: objectID, PreferenceKey: prefKey,
		GraphPath: append([]string(nil), path...), Reason: reason,
		Attempts: 1, Status: model.PendingStatusOpen, LastError: cause.Error(),
		CreatedAt: now, UpdatedAt: now,
		Executions: []model.Execution{{Attempt: 1, At: now, OK: false, Error: cause.Error()}},
	}
	st.Pending = append(st.Pending, item)
	return &st.Pending[len(st.Pending)-1]
}
