package main

import (
	"fmt"
	"time"

	"code-routing/internal/domain"
	"code-routing/internal/routing"
)

func runLeaseAndRevoke(svc *routing.Service, clock *domain.FakeClock,
	a *assertion, report *ScenarioReport, firstQueryID string) {

	// Phase 4: acquire leases with different TTLs, then expire the short one.
	lease, err := svc.AcquireLease(routing.AcquireLeaseRequest{
		FragmentID: "frag-go-checkout-01", Holder: "reviewer-a",
		Reason: "code review", TTLSeconds: 3600,
	})
	must(err)
	shortLease, err := svc.AcquireLease(routing.AcquireLeaseRequest{
		FragmentID: "frag-py-inventory-01", Holder: "reviewer-b",
		Reason: "inventory audit", TTLSeconds: 600,
	})
	must(err)

	_, err = svc.ReleaseLease(lease.ID, "intruder")
	a.check("非持有人不能释放租约", err != nil, "")

	clock.Advance(30 * time.Minute)
	expired, err := svc.SweepExpiredLeases()
	must(err)
	a.check("短租约到期被清扫", contains(expired, shortLease.ID),
		fmt.Sprintf("%v", expired))

	reconcileBefore := svc.Reconcile()
	report.ReconcileBefore = reconcileBefore
	a.check("撤销前对账健康", reconcileBefore.Healthy, "")

	// Phase 5: revoke the checkout repository permission.
	result, err := svc.RevokeRepository("repo-checkout-go",
		"credential rotated; access withdrawn")
	must(err)
	report.RevokeResult = result
	a.check("撤销立即删除 checkout 缓存片段",
		len(result.DeletedFragments) == 2, fmt.Sprintf("%v", result.DeletedFragments))
	a.check("撤销强制释放活跃租约",
		contains(result.ReleasedLeases, lease.ID),
		fmt.Sprintf("%v", result.ReleasedLeases))
	a.check("撤销失效历史响应",
		contains(result.InvalidatedQueries, firstQueryID),
		fmt.Sprintf("%v", result.InvalidatedQueries))

	for _, frag := range svc.Fragments() {
		if frag.RepoID == "repo-checkout-go" {
			a.check("删除片段内容被清空且状态=deleted",
				frag.Status == domain.CacheDeleted && frag.Content == "",
				frag.ID)
		}
	}

	var firstQuery *domain.QueryRecord
	for _, query := range svc.Queries() {
		if query.ID == firstQueryID {
			queryCopy := query
			firstQuery = &queryCopy
		}
	}
	a.check("历史响应带失效原因",
		firstQuery != nil && firstQuery.Invalidated &&
			firstQuery.InvalidReason != "", "")

	// Routing after revocation must not serve the deleted fragments.
	post, err := svc.Route(routing.QueryRequest{
		Service: "checkout", Keywords: []string{"order"}, Title: "post-revoke",
	})
	must(err)
	report.QueryIDs = append(report.QueryIDs, post.ID)
	a.check("撤销后路由不再产出 checkout 证据", len(post.Evidence) == 0,
		fmt.Sprintf("%d", len(post.Evidence)))
	a.check("撤销后路由产出不可达缺口",
		hasGapReason(post.Gaps, routing.GapNoImplementation), "")

	// A lease on a deleted fragment is refused.
	_, err = svc.AcquireLease(routing.AcquireLeaseRequest{
		FragmentID: "frag-go-checkout-02", Holder: "reviewer-c", TTLSeconds: 60,
	})
	a.check("删除片段拒绝新租约", err != nil, "")

	reconcileAfter := svc.Reconcile()
	report.ReconcileAfter = reconcileAfter
	a.check("撤销后对账仍健康（无孤儿租约/悬空响应）",
		reconcileAfter.Healthy,
		fmt.Sprintf("orphans=%v invalid=%v",
			reconcileAfter.OrphanLeases,
			reconcileAfter.InvalidQueriesOnRevoked))
	a.check("对账记录已删除片段数=2",
		reconcileAfter.DeletedFragments == 2,
		fmt.Sprintf("%d", reconcileAfter.DeletedFragments))

	// Persistence: reload from JSON and verify state survives restart.
	reloaded := reloadService(svc, clock)
	var reloadedQuery *domain.QueryRecord
	for _, query := range reloaded.Queries() {
		if query.ID == firstQueryID {
			queryCopy := query
			reloadedQuery = &queryCopy
		}
	}
	a.check("JSON 重载后失效标记保留",
		reloadedQuery != nil && reloadedQuery.Invalidated, "")
	a.check("JSON 重载后租约状态保留",
		leaseStatus(reloaded, lease.ID) == domain.LeaseReleased, "")
}

func leaseStatus(svc *routing.Service, leaseID string) string {
	for _, lease := range svc.Leases() {
		if lease.ID == leaseID {
			return lease.Status
		}
	}
	return ""
}
