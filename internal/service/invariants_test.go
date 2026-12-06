package service_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"handoff-gateway/internal/domain"
	"handoff-gateway/internal/service"
)

func TestHandoffFailureDoesNotExpandAuthorizationAndRevokesOldAgent(t *testing.T) {
	t.Parallel()
	svc, _ := newSeededService(t)
	request := service.HandoffRequest{
		Actor:         managerActor(),
		TaskID:        service.SeedTaskFailure,
		SourceAgentID: service.SeedAgentFailOld,
		TargetAgentID: service.SeedAgentFailNew,
		LeaseTTL:      2 * time.Hour,
	}
	handoff, err := svc.CreateHandoff(request)
	if err != nil {
		t.Fatalf("create failure handoff: %v", err)
	}
	for _, item := range handoff.Checklist {
		handoff, err = svc.ConfirmItem(handoff.ID, item.ID, service.ItemAction{Actor: managerActor()})
		if err != nil {
			t.Fatalf("confirm %s: %v", item.ID, err)
		}
	}
	beforeActive, err := svc.Grants(service.GrantFilter{
		TaskID: service.SeedTaskFailure, Status: domain.GrantActive,
	})
	if err != nil {
		t.Fatalf("list active before failure: %v", err)
	}
	if len(beforeActive) != 2 {
		t.Fatalf("seed old active grants = %d, want 2", len(beforeActive))
	}

	failed, err := svc.FailHandoff(handoff.ID, managerActor(), "mock injected delivery failure")
	if err != nil {
		t.Fatalf("FailHandoff: %v", err)
	}
	if failed.Status != domain.HandoffFailed || failed.FailureReason == "" {
		t.Fatalf("failed handoff = %+v", failed)
	}
	failureRuns, err := svc.Runs()
	if err != nil {
		t.Fatalf("list runs after failure: %v", err)
	}
	for _, run := range failureRuns {
		if run.ID == failed.RunID && run.Status != domain.RunFailed {
			t.Fatalf("failed handoff run status = %s, want failed", run.Status)
		}
	}

	handoffGrants, err := svc.Grants(service.GrantFilter{HandoffID: handoff.ID})
	if err != nil {
		t.Fatalf("list handoff grants: %v", err)
	}
	for _, grant := range handoffGrants {
		if grant.Status != domain.GrantRevoked {
			t.Fatalf("new grant %s status = %s, want revoked", grant.ID, grant.Status)
		}
	}
	taskActive, err := svc.Grants(service.GrantFilter{
		TaskID: service.SeedTaskFailure, Status: domain.GrantActive,
	})
	if err != nil {
		t.Fatalf("list active after failure: %v", err)
	}
	if len(taskActive) != 0 {
		t.Fatalf("active grants after failure = %d, want 0: %#v", len(taskActive), taskActive)
	}

	newTarget := domain.Actor{ID: service.SeedAgentFailNew, Role: domain.RoleAgent}
	if _, err := svc.Recall(service.RecallRequest{
		Actor: newTarget, MemoryID: failed.Checklist[0].MemoryID,
		GrantID: failed.Checklist[0].GrantID, HandoffID: failed.ID, RunNumber: failed.RunNumber,
	}); !errors.Is(err, domain.ErrExpired) {
		t.Fatalf("failed-target recall error = %v, want ErrExpired/revoked", err)
	}
	oldSource := domain.Actor{ID: service.SeedAgentFailOld, Role: domain.RoleAgent}
	if _, err := svc.Recall(service.RecallRequest{
		Actor: oldSource, MemoryID: "mem-fail-brief", GrantID: "grant-fail-old-brief",
		LeaseID: service.SeedFailOldLeaseID, RunNumber: 2,
	}); !errors.Is(err, domain.ErrExpired) {
		t.Fatalf("old-agent recall after failure error = %v, want revoked/expired", err)
	}

	report, err := svc.Reconcile()
	if err != nil {
		t.Fatalf("reconcile after failure: %v", err)
	}
	if !report.OK {
		t.Fatalf("reconcile failed: %v", report.Mismatches)
	}
}

func TestTaskEndRevokesOldAgentAndNewAgent(t *testing.T) {
	t.Parallel()
	svc, _ := newSeededService(t)
	handoff := createAndConfirmPrimary(t, svc, time.Minute)

	oldBefore, err := svc.Recall(service.RecallRequest{
		Actor:    domain.Actor{ID: service.SeedAgentOld, Role: domain.RoleAgent},
		MemoryID: "mem-brief", GrantID: "grant-old-brief",
		LeaseID: service.SeedOldLeaseID, RunNumber: 1,
	})
	if err != nil {
		t.Fatalf("old agent should still have seed access before task end: %v", err)
	}
	if oldBefore.Run.Number != 1 {
		t.Fatalf("old recall run = %d, want 1", oldBefore.Run.Number)
	}

	completed, err := svc.CompleteHandoff(handoff.ID, managerActor())
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if completed.Status != domain.HandoffCompleted {
		t.Fatalf("status = %s, want completed", completed.Status)
	}
	completedRuns, err := svc.Runs()
	if err != nil {
		t.Fatalf("list runs after complete: %v", err)
	}
	for _, run := range completedRuns {
		if run.ID == handoff.RunID && run.Status != domain.RunCompleted {
			t.Fatalf("handoff run status = %s, want completed", run.Status)
		}
	}
	if _, err := svc.Recall(service.RecallRequest{
		Actor:    domain.Actor{ID: service.SeedAgentOld, Role: domain.RoleAgent},
		MemoryID: "mem-brief", GrantID: "grant-old-brief",
		LeaseID: service.SeedOldLeaseID, RunNumber: 1,
	}); !errors.Is(err, domain.ErrExpired) {
		t.Fatalf("old agent after complete error = %v, want revocation", err)
	}
	first := handoff.Checklist[0]
	if _, err := svc.Recall(targetRecall(handoff, first)); !errors.Is(err, domain.ErrExpired) {
		t.Fatalf("new agent after complete error = %v, want revocation", err)
	}
	report, err := svc.Reconcile()
	if err != nil || !report.OK {
		t.Fatalf("reconcile after complete err=%v report=%+v", err, report)
	}
}

func TestExpiredLeaseBlocksRecallAndMarksState(t *testing.T) {
	t.Parallel()
	svc, clock := newSeededService(t)
	handoff := createAndConfirmPrimary(t, svc, time.Minute)
	first := handoff.Checklist[0]
	req := targetRecall(handoff, first)
	if _, err := svc.Recall(req); err != nil {
		t.Fatalf("recall before expiry: %v", err)
	}

	clock.Advance(2 * time.Minute)
	_, err := svc.Recall(req)
	if !errors.Is(err, domain.ErrExpired) {
		t.Fatalf("recall after lease expiry error = %v, want ErrExpired", err)
	}
	report, err := svc.Reconcile()
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if !report.OK || report.ExpiredLeaseCount < 1 {
		t.Fatalf("reconcile ok=%v expiredLeases=%d mismatches=%v",
			report.OK, report.ExpiredLeaseCount, report.Mismatches)
	}
	leases, err := svc.Leases()
	if err != nil {
		t.Fatalf("list leases: %v", err)
	}
	for _, lease := range leases {
		if lease.ID == handoff.LeaseID && lease.Status != domain.LeaseExpired {
			t.Fatalf("handoff lease status = %s, want expired", lease.Status)
		}
	}
	grants, err := svc.Grants(service.GrantFilter{HandoffID: handoff.ID})
	if err != nil {
		t.Fatalf("list grants: %v", err)
	}
	for _, grant := range grants {
		if grant.Status != domain.GrantExpired {
			t.Fatalf("grant %s status = %s, want expired", grant.ID, grant.Status)
		}
	}
}

func TestReconcileDetectsTamperedSnapshotHash(t *testing.T) {
	t.Parallel()
	svc, _ := newSeededService(t)
	handoff, err := svc.CreateHandoff(primaryRequest(0))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(handoff.ID) == 0 {
		t.Fatal("empty handoff id")
	}
	if err := svc.Store().Update(func(data *domain.Data) error {
		data.Snapshots[0].Hash = "tampered-hash"
		return nil
	}); err != nil {
		t.Fatalf("tamper snapshot: %v", err)
	}
	report, err := svc.Reconcile()
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if report.OK {
		t.Fatal("expected tampered snapshot to fail reconciliation")
	}
	joined := strings.Join(report.Mismatches, "; ")
	if !strings.Contains(joined, "checksum mismatch") {
		t.Fatalf("mismatches %q do not mention checksum", joined)
	}
}
