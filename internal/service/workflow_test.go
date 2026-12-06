package service_test

import (
	"errors"
	"testing"

	"handoff-gateway/internal/domain"
	"handoff-gateway/internal/service"
)

func TestPreviewTrimsMemoriesAndOrdersDeadlines(t *testing.T) {
	t.Parallel()
	svc, _ := newSeededService(t)
	preview, err := svc.PreviewHandoff(primaryRequest(0))
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if preview.NextRunNumber != 3 {
		t.Fatalf("NextRunNumber = %d, want 3", preview.NextRunNumber)
	}
	wantOrder := []string{"mem-decision", "mem-contract", "mem-run-policy", "mem-brief"}
	if len(preview.Items) != len(wantOrder) {
		t.Fatalf("eligible items = %d, want %d: %#v", len(preview.Items), len(wantOrder), preview.Items)
	}
	for i, want := range wantOrder {
		if preview.Items[i].MemoryID != want {
			t.Fatalf("item %d = %s, want %s (order=%v)", i, preview.Items[i].MemoryID, want, itemIDs(preview.Items))
		}
		if preview.Items[i].Deadline.IsZero() {
			t.Fatalf("item %s has no deadline", want)
		}
		if preview.Items[i].Status != domain.ItemPending {
			t.Fatalf("item %s status = %s, want pending", want, preview.Items[i].Status)
		}
	}
	reasons := make(map[string]string, len(preview.Excluded))
	for _, excluded := range preview.Excluded {
		reasons[excluded.MemoryID] = excluded.Reason
	}
	wantReasons := map[string]string{
		"mem-other-task":        "outside_task",
		"mem-expired":           "memory_expired",
		"mem-revoked":           "memory_revoked",
		"mem-restricted-secret": "restricted_memory_not_authorized",
	}
	for memoryID, wantReason := range wantReasons {
		if reasons[memoryID] != wantReason {
			t.Fatalf("exclusion %s reason = %q, want %q (all=%v)", memoryID, reasons[memoryID], wantReason, reasons)
		}
	}
}

func itemIDs(items []domain.ChecklistItem) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.MemoryID)
	}
	return out
}

func TestFullHandoffConfirmActivateAndRecall(t *testing.T) {
	t.Parallel()
	svc, _ := newSeededService(t)
	handoff := createAndConfirmPrimary(t, svc, 0)
	if handoff.Status != domain.HandoffSucceeded || handoff.LeaseID == "" {
		t.Fatalf("unexpected activated handoff: status=%s lease=%q", handoff.Status, handoff.LeaseID)
	}
	for _, item := range handoff.Checklist {
		result, err := svc.Recall(targetRecall(handoff, item))
		if err != nil {
			t.Fatalf("recall %s: %v", item.MemoryID, err)
		}
		if result.Memory.ID != item.MemoryID || result.Grant.ID != item.GrantID {
			t.Fatalf("recall result anchors mismatch for %s", item.MemoryID)
		}
		if result.Run.Number != handoff.RunNumber || result.SnapshotID == "" {
			t.Fatalf("recall missing run/snapshot anchor: run=%d snapshot=%q", result.Run.Number, result.SnapshotID)
		}
	}

	first := handoff.Checklist[0]
	rogueRequest := targetRecall(handoff, first)
	rogueRequest.Actor = domain.Actor{ID: service.SeedAgentRogue, Role: domain.RoleAgent}
	if _, err := svc.Recall(rogueRequest); !errors.Is(err, domain.ErrPermission) {
		t.Fatalf("rogue replay error = %v, want ErrPermission", err)
	}

	forgedRun := targetRecall(handoff, first)
	forgedRun.RunNumber = handoff.RunNumber + 999
	if _, err := svc.Recall(forgedRun); !errors.Is(err, domain.ErrSnapshot) {
		t.Fatalf("forged run error = %v, want ErrSnapshot", err)
	}

	_, err := svc.ConfirmItem(handoff.ID, first.ID, service.ItemAction{
		Actor: domain.Actor{ID: service.SeedAgentOld, Role: domain.RoleAgent},
	})
	if !errors.Is(err, domain.ErrPermission) {
		t.Fatalf("agent confirm error = %v, want ErrPermission", err)
	}

	report, err := svc.Reconcile()
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if !report.OK {
		t.Fatalf("reconcile mismatches: %v", report.Mismatches)
	}
}
