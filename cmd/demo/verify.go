package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lsafjasf/20261207/internal/engine"
	"github.com/lsafjasf/20261207/internal/model"
	"github.com/lsafjasf/20261207/internal/store"
)

func printReport(rep *model.ReconcileReport) {
	fmt.Printf(" 报告 %s：%s %q → %q；受影响对象 %d 个；租约核对 %d 条\n",
		rep.ID, rep.PreferenceKey, rep.OldValue, rep.NewValue, rep.TotalAffected, len(rep.LeaseChecks))
	for _, en := range rep.Entries {
		lease := ""
		if en.Lock != nil {
			lease = fmt.Sprintf(" | lease=%s active=%v expires=%s",
				en.Lock.Owner, en.Lock.Active, en.Lock.ExpiresAt.Format("15:04:05"))
		}
		errText := ""
		if en.Error != "" {
			errText = " | error=" + clip(en.Error, 48)
		}
		fmt.Printf("   d%d %-26s %-20s path=%s%s%s\n",
			en.Depth, en.ObjectID, en.Decision, strings.Join(en.GraphPath, " → "), lease, errText)
	}
	fmt.Printf(" 决策计数：%v\n", rep.Counts)
}

func verifyAfterCorrection(eng *engine.Engine, r *reporter, rep *model.ReconcileReport) {
	var corr model.Correction
	var rb model.RollbackPoint
	var pending model.PendingItem
	var hasPending bool
	var sentEvt *model.HistoryEvent
	var lockSum *model.Lock
	var objs = map[string]*model.Object{}

	viewState(eng, func(st *store.State) {
		if len(st.Corrections) == 1 {
			corr = st.Corrections[0]
		}
		if len(st.Rollbacks) == 1 {
			rb = st.Rollbacks[0]
		}
		for i := range st.Pending {
			if st.Pending[i].ObjectID == engine.NodeRecVideos {
				pending = st.Pending[i]
				hasPending = true
			}
		}
		for i := range st.History {
			if st.History[i].Type == "sent_result" {
				sentEvt = &st.History[i]
			}
		}
		for i := range st.Locks {
			if st.Locks[i].ID == engine.LockSummaryWeekly {
				lockSum = &st.Locks[i]
			}
		}
		for id, o := range st.Objects {
			objs[id] = o
		}
	})

	r.Check("纠正版本记录 v1→v2 且旧值 golang 保留",
		corr.FromVersion == 1 && corr.ToVersion == 2 &&
			corr.OldValue == engine.OldTopic && corr.NewValue == engine.NewTopic,
		fmt.Sprintf("%s %s(%d)->%s(%d)", corr.ID, corr.OldValue, corr.FromVersion, corr.NewValue, corr.ToVersion))
	r.Check("回退点记录旧偏好值与 9 个对象快照",
		rb.PreferenceValue == engine.OldTopic && rb.PreferenceVersion == 1 &&
			len(rb.ObjectSnapshots) == 9 && rb.CorrectionID == corr.ID,
		fmt.Sprintf("%s snapshots=%d", rb.ID, len(rb.ObjectSnapshots)))

	eSum := entryByID(rep, engine.NodeSummaryWeekly)
	r.Check("锁定摘要决策=skipped_locked（不自动改写）",
		eSum != nil && eSum.Decision == model.DecisionSkippedLocked, reasonOf(eSum))
	r.Check("锁定摘要租约有效且归属 review-bot",
		eSum != nil && eSum.Lock != nil && eSum.Lock.Active && eSum.Lock.Owner == "review-bot",
		leaseDetail(eSum))
	r.Check("锁定摘要内容仍为旧偏好 golang/v1",
		objs[engine.NodeSummaryWeekly] != nil &&
			strings.Contains(objs[engine.NodeSummaryWeekly].Content, "golang") &&
			strings.Contains(objs[engine.NodeSummaryWeekly].Content, "v1") &&
			!strings.Contains(objs[engine.NodeSummaryWeekly].Content, "rust"),
		clip(objs[engine.NodeSummaryWeekly].Content, 60))
	r.Check("locks.json 锁定结果快照保留旧值",
		lockSum != nil && strings.Contains(lockSum.LockedContent, "golang") &&
			lockSum.LockedContentVersion == 1,
		lockSum.ID)

	eCacheArt := entryByID(rep, engine.NodeCacheArticles)
	r.Check("30 分钟短租约已过期（active=false, status=expired）",
		eCacheArt != nil && eCacheArt.Lock != nil && !eCacheArt.Lock.Active &&
			eCacheArt.Lock.Status == model.LockStatusExpired, leaseDetail(eCacheArt))
	r.Check("过期租约不阻断：文章缓存更新为 rust/v2",
		objs[engine.NodeCacheArticles] != nil &&
			strings.Contains(objs[engine.NodeCacheArticles].Content, "rust") &&
			strings.Contains(objs[engine.NodeCacheArticles].Content, "v2"),
		clip(objs[engine.NodeCacheArticles].Content, 60))

	eArt := entryByID(rep, engine.NodeRecArticles)
	r.Check("未锁定文章推荐决策=updated 且内容切换到 rust",
		eArt != nil && eArt.Decision == model.DecisionUpdated &&
			objs[engine.NodeRecArticles] != nil &&
			strings.Contains(objs[engine.NodeRecArticles].Content, "rust"),
		reasonOf(eArt))

	eVid := entryByID(rep, engine.NodeRecVideos)
	r.Check("视频推荐重算异常 → 决策=pending_recompute",
		eVid != nil && eVid.Decision == model.DecisionPending && eVid.Error != "",
		errOf(eVid))
	r.Check("待重算列表保留异常项与 1 次失败执行",
		hasPending && pending.Attempts == 1 && len(pending.Executions) == 1 &&
			!pending.Executions[0].OK && strings.Contains(pending.Executions[0].Error, "503"),
		fmt.Sprintf("%s attempts=%d", pending.ID, pending.Attempts))
	r.Check("异常对象保留最后一次旧内容（golang）",
		objs[engine.NodeRecVideos] != nil &&
			strings.Contains(objs[engine.NodeRecVideos].Content, "golang"),
		clip(objs[engine.NodeRecVideos].Content, 50))

	eCacheSum := entryByID(rep, engine.NodeCacheSummary)
	r.Check("锁定摘要的缓存镜像核对为 unchanged（跟随旧锁定值）",
		eCacheSum != nil && eCacheSum.Decision == model.DecisionUnchanged &&
			strings.Contains(objs[engine.NodeCacheSummary].Content, "golang"),
		reasonOf(eCacheSum))

	eDig := entryByID(rep, engine.NodeDigestW48)
	eDel := entryByID(rep, engine.NodeDeliveryW48)
	r.Check("已发送摘要包与投递记录=retained_history",
		eDig != nil && eDig.Decision == model.DecisionRetainedHistory &&
			eDel != nil && eDel.Decision == model.DecisionRetainedHistory, "")
	r.Check("已发送结果内容冻结在旧偏好 golang",
		strings.Contains(objs[engine.NodeDigestW48].Content, "golang") &&
			!strings.Contains(objs[engine.NodeDigestW48].Content, "rust") &&
			strings.Contains(objs[engine.NodeDeliveryW48].Content, "投递回执"),
		clip(objs[engine.NodeDigestW48].Content, 50))
	r.Check("history 中 sent_result 快照保留旧偏好",
		sentEvt != nil && sentEvt.Payload["preference_value"] == engine.OldTopic &&
			fmt.Sprintf("%v", sentEvt.Payload["preference_version"]) == "1",
		func() string {
			if sentEvt == nil {
				return "missing"
			}
			return sentEvt.ID
		}())

	r.Check("报告差异范围包含 2 条资源租约核对", len(rep.LeaseChecks) == 2,
		fmt.Sprintf("lease_checks=%d", len(rep.LeaseChecks)))
}

func verifyAfterRetry(eng *engine.Engine, r *reporter, retry *engine.RetryResult) {
	var vid, cacheVid *model.Object
	var item model.PendingItem
	viewState(eng, func(st *store.State) {
		vid = st.Objects[engine.NodeRecVideos]
		cacheVid = st.Objects[engine.NodeCacheVideos]
		for _, it := range st.Pending {
			if it.ObjectID == engine.NodeRecVideos {
				item = it
			}
		}
	})
	r.Check("重试执行成功", retry.OK && retry.Error == "", retry.Error)
	r.Check("待重算项保留两次执行（首次失败、二次成功）",
		item.Attempts == 2 && len(item.Executions) == 2 &&
			!item.Executions[0].OK && item.Executions[1].OK &&
			item.Status == model.PendingStatusResolved,
		fmt.Sprintf("attempts=%d status=%s", item.Attempts, item.Status))
	r.Check("重试级联刷新视频缓存",
		containsID(retry.UpdatedObjects, engine.NodeRecVideos) &&
			containsID(retry.UpdatedObjects, engine.NodeCacheVideos),
		fmt.Sprintf("%v", retry.UpdatedObjects))
	r.Check("视频推荐最终更新为 rust/v2",
		vid != nil && strings.Contains(vid.Content, "rust") &&
			strings.Contains(vid.Content, "v2"), clip(vid.Content, 60))
	r.Check("视频缓存级联更新为 rust",
		cacheVid != nil && strings.Contains(cacheVid.Content, "rust"),
		clip(cacheVid.Content, 60))
}

func verifyAfterRollback(eng *engine.Engine, r *reporter, rb *engine.RollbackResult, dataDir string) {
	var art, root, sum *model.Object
	viewState(eng, func(st *store.State) {
		art = st.Objects[engine.NodeRecArticles]
		root = st.Objects[engine.RootPreferenceID]
		sum = st.Objects[engine.NodeSummaryWeekly]
	})
	r.Check("回退结果恢复旧偏好 golang/v1",
		rb.PreferenceValue == engine.OldTopic && rb.PreferenceVersion == 1 &&
			len(rb.RestoredObjects) == 9,
		fmt.Sprintf("restored=%d", len(rb.RestoredObjects)))
	r.Check("回退后未锁定文章推荐恢复 golang",
		art != nil && strings.Contains(art.Content, "golang") &&
			!strings.Contains(art.Content, "rust"), clip(art.Content, 50))
	r.Check("回退后偏好根恢复 golang/v1",
		root != nil && strings.Contains(root.Content, "golang") &&
			strings.Contains(root.Content, "v1"), clip(root.Content, 50))
	r.Check("锁定摘要在纠正与回退全程保持旧值",
		sum != nil && strings.Contains(sum.Content, "golang"), clip(sum.Content, 50))
	data, err := os.ReadFile(filepath.Join(dataDir, "rollback_points.json"))
	r.Check("rollback_points.json 持久保留旧值与执行时间",
		err == nil && strings.Contains(string(data), `"preference_value": "golang"`) &&
			strings.Contains(string(data), `"executed_at"`),
		"rollback_points.json")
}

func reasonOf(e *model.DiffEntry) string {
	if e == nil {
		return "entry missing"
	}
	return e.Reason
}

func errOf(e *model.DiffEntry) string {
	if e == nil {
		return "entry missing"
	}
	return e.Error
}

func leaseDetail(e *model.DiffEntry) string {
	if e == nil || e.Lock == nil {
		return "no lease"
	}
	return fmt.Sprintf("lock=%s owner=%s active=%v status=%s",
		e.Lock.LockID, e.Lock.Owner, e.Lock.Active, e.Lock.Status)
}

func containsID(list []string, id string) bool {
	for _, v := range list {
		if v == id {
			return true
		}
	}
	return false
}
