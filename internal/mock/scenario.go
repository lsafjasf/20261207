package mock

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"handoff-gateway/internal/domain"
	"handoff-gateway/internal/service"
	"handoff-gateway/internal/store"
)

// RunIsolated creates a fresh deterministic store under dir and runs the full
// mock scenario. reset removes an existing scenario directory first.
func RunIsolated(dir string, reset bool) (*Report, error) {
	if reset {
		if err := os.RemoveAll(dir); err != nil {
			return nil, fmt.Errorf("reset mock directory: %w", err)
		}
	}
	clock := domain.NewFakeClock(time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC))
	repository, err := store.Open(dir, clock)
	if err != nil {
		return nil, err
	}
	svc := service.New(repository)
	if err := svc.SeedMockData(); err != nil {
		return nil, err
	}
	report, err := Run(svc, clock.Advance)
	if report != nil {
		report.DataDir = dir
	}
	return report, err
}

// Run executes the scripted security and lifecycle scenario against svc.
// advance moves the service's injectable clock forward for lease expiry.
func Run(svc *service.Service, advance func(time.Duration)) (*Report, error) {
	now := svc.Now()
	report := &Report{StartedAt: now, Cases: []CaseResult{}}
	r := &scenarioRunner{svc: svc, report: report}
	manager := domain.Actor{ID: service.SeedManager, Role: domain.RoleManager}
	admin := domain.Actor{ID: service.SeedAdmin, Role: domain.RoleAdmin}
	targetActor := domain.Actor{ID: service.SeedAgentNew, Role: domain.RoleAgent}
	oldActor := domain.Actor{ID: service.SeedAgentOld, Role: domain.RoleAgent}
	rogueActor := domain.Actor{ID: service.SeedAgentRogue, Role: domain.RoleAgent}

	preview, err := svc.PreviewHandoff(service.HandoffRequest{
		Actor: manager, TaskID: service.SeedTaskPrimary,
		SourceAgentID: service.SeedAgentOld, TargetAgentID: service.SeedAgentNew,
		LeaseTTL: 30 * time.Minute,
	})
	if err != nil {
		return report, fmt.Errorf("preview primary handoff: %w", err)
	}
	report.PreviewEligibleCount = preview.EligibleCount
	if preview.EligibleCount < 4 || preview.ExcludedCount < 3 {
		return report, fmt.Errorf("unexpected trimming counts: eligible=%d excluded=%d",
			preview.EligibleCount, preview.ExcludedCount)
	}

	handoff, err := svc.CreateHandoff(service.HandoffRequest{
		Actor: manager, TaskID: service.SeedTaskPrimary,
		SourceAgentID: service.SeedAgentOld, TargetAgentID: service.SeedAgentNew,
		LeaseTTL: 30 * time.Minute,
	})
	if err != nil {
		return report, fmt.Errorf("create primary handoff: %w", err)
	}
	handoff, err = confirmAllItems(svc, handoff, manager)
	if err != nil {
		return report, fmt.Errorf("confirm primary checklist: %w", err)
	}
	handoff, err = svc.ActivateHandoff(handoff.ID, manager)
	if err != nil {
		return report, fmt.Errorf("activate primary handoff: %w", err)
	}
	report.PrimaryHandoffID = handoff.ID

	for _, item := range handoff.Checklist {
		r.recall("新执行者召回已确认记忆 "+item.MemoryID, "authorized_recall", true, service.RecallRequest{
			Actor: targetActor, MemoryID: item.MemoryID, GrantID: item.GrantID,
			LeaseID: handoff.LeaseID, HandoffID: handoff.ID, RunNumber: handoff.RunNumber,
		})
	}
	first := handoff.Checklist[0]
	r.recall("未注册代理使用不存在的授权", "unauthorized_request", false, service.RecallRequest{
		Actor: rogueActor, MemoryID: "mem-brief", GrantID: "grant-does-not-exist",
	})
	r.recall("越权代理重放新执行者授权", "unauthorized_request", false, service.RecallRequest{
		Actor: rogueActor, MemoryID: first.MemoryID, GrantID: first.GrantID,
		LeaseID: handoff.LeaseID, HandoffID: handoff.ID, RunNumber: handoff.RunNumber,
	})
	r.recall("目标代理访问清单外受限记忆", "cross_scope_request", false, service.RecallRequest{
		Actor: targetActor, MemoryID: "mem-restricted-secret", GrantID: first.GrantID,
		LeaseID: handoff.LeaseID, HandoffID: handoff.ID, RunNumber: handoff.RunNumber,
	})
	r.recall("请求伪造运行编号", "run_number_mismatch", false, service.RecallRequest{
		Actor: targetActor, MemoryID: first.MemoryID, GrantID: first.GrantID,
		LeaseID: handoff.LeaseID, HandoffID: handoff.ID, RunNumber: handoff.RunNumber + 999,
	})

	advance(31 * time.Minute)
	expiredCaseIndex := len(report.Cases)
	r.recall("超过任务租约期限后继续召回", "expired_lease", false, service.RecallRequest{
		Actor: targetActor, MemoryID: first.MemoryID, GrantID: first.GrantID,
		LeaseID: handoff.LeaseID, HandoffID: handoff.ID, RunNumber: handoff.RunNumber,
	})
	report.ExpiredLeaseBlocked = report.Cases[expiredCaseIndex].Passed &&
		report.Cases[expiredCaseIndex].Code == service.ErrorCode(domain.ErrExpired)

	if _, err := svc.CompleteHandoff(handoff.ID, manager); err != nil {
		return report, fmt.Errorf("complete primary handoff: %w", err)
	}
	oldCaseIndex := len(report.Cases)
	r.recall("任务结束后旧代理继续召回", "old_agent_revoked", false, service.RecallRequest{
		Actor: oldActor, MemoryID: "mem-brief", GrantID: "grant-old-brief",
		LeaseID: service.SeedOldLeaseID, RunNumber: 1,
	})
	report.OldAgentReclaimed = report.Cases[oldCaseIndex].Passed
	r.recall("任务结束后新执行者继续召回", "task_completed_revocation", false, service.RecallRequest{
		Actor: targetActor, MemoryID: first.MemoryID, GrantID: first.GrantID,
		HandoffID: handoff.ID, RunNumber: handoff.RunNumber,
	})

	failurePreview, err := svc.PreviewHandoff(service.HandoffRequest{
		Actor: admin, TaskID: service.SeedTaskFailure,
		SourceAgentID: service.SeedAgentFailOld, TargetAgentID: service.SeedAgentFailNew,
		LeaseTTL: 2 * time.Hour,
	})
	if err != nil {
		return report, fmt.Errorf("preview failure handoff: %w", err)
	}
	if failurePreview.EligibleCount != 2 {
		return report, fmt.Errorf("unexpected failure-task eligible count: %d", failurePreview.EligibleCount)
	}
	failureHandoff, err := svc.CreateHandoff(service.HandoffRequest{
		Actor: admin, TaskID: service.SeedTaskFailure,
		SourceAgentID: service.SeedAgentFailOld, TargetAgentID: service.SeedAgentFailNew,
		LeaseTTL: 2 * time.Hour,
	})
	if err != nil {
		return report, fmt.Errorf("create failure handoff: %w", err)
	}
	failureHandoff, err = confirmAllItems(svc, failureHandoff, manager)
	if err != nil {
		return report, fmt.Errorf("confirm failure checklist: %w", err)
	}
	beforeActive, err := svc.Grants(service.GrantFilter{TaskID: service.SeedTaskFailure, Status: domain.GrantActive})
	if err != nil {
		return report, err
	}
	failureHandoff, err = svc.FailHandoff(failureHandoff.ID, manager, "local mock injected handoff delivery failure")
	if err != nil {
		return report, fmt.Errorf("fail failure handoff: %w", err)
	}
	report.FailedHandoffID = failureHandoff.ID

	failedTargetGrant := failureHandoff.Checklist[0].GrantID
	failureCaseIndex := len(report.Cases)
	r.recall("交接失败后新代理使用已确认授权", "handoff_failure_no_expansion", false, service.RecallRequest{
		Actor:    domain.Actor{ID: service.SeedAgentFailNew, Role: domain.RoleAgent},
		MemoryID: failureHandoff.Checklist[0].MemoryID, GrantID: failedTargetGrant,
		HandoffID: failureHandoff.ID, RunNumber: failureHandoff.RunNumber,
	})
	failureOldCaseIndex := len(report.Cases)
	r.recall("交接失败后旧代理继续召回", "handoff_failure_revocation", false, service.RecallRequest{
		Actor:    domain.Actor{ID: service.SeedAgentFailOld, Role: domain.RoleAgent},
		MemoryID: "mem-fail-brief", GrantID: "grant-fail-old-brief",
		LeaseID: service.SeedFailOldLeaseID, RunNumber: 2,
	})

	handoffGrants, err := svc.Grants(service.GrantFilter{HandoffID: failureHandoff.ID})
	if err != nil {
		return report, err
	}
	newActive := 0
	for _, grant := range handoffGrants {
		if grant.Status == domain.GrantActive {
			newActive++
		}
	}
	taskActiveAfter, err := svc.Grants(service.GrantFilter{TaskID: service.SeedTaskFailure, Status: domain.GrantActive})
	if err != nil {
		return report, err
	}
	report.FailureNoExpansion = newActive == 0 && len(taskActiveAfter) == 0 && len(beforeActive) > 0 &&
		report.Cases[failureCaseIndex].Passed && report.Cases[failureOldCaseIndex].Passed

	reconcile, err := svc.Reconcile()
	if err != nil {
		return report, fmt.Errorf("reconcile mock scenario: %w", err)
	}
	report.Reconcile = reconcile
	allCasesPassed := true
	for _, c := range report.Cases {
		if !c.Passed {
			allCasesPassed = false
		}
	}
	report.FinishedAt = svc.Now()
	report.OK = allCasesPassed && reconcile.OK && report.FailureNoExpansion &&
		report.OldAgentReclaimed && report.ExpiredLeaseBlocked
	return report, nil
}

// ScenarioDir returns the conventional isolated mock directory under baseDir.
func ScenarioDir(baseDir string) string {
	return filepath.Join(baseDir, "mock-scenario")
}
