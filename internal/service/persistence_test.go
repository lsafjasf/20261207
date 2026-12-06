package service_test

import (
	"context"
	"testing"

	"redaction-gateway/internal/domain"
	"redaction-gateway/internal/service"
)

func TestStateAndReceiptsSurviveServiceRestart(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	first, err := service.New(directory)
	if err != nil {
		t.Fatalf("create first service: %v", err)
	}

	fixture := sensitiveFixture(t)
	caseRecord := ingestFixture(t, first, fixture, domain.PurposeModelTraining, operatorActor)
	caseRecord = detectAndConfirm(t, first, caseRecord.ID, reviewerActor)
	caseRecord, err = first.Redact(context.Background(), caseRecord.ID, operatorActor)
	if err != nil {
		t.Fatalf("redact before restart: %v", err)
	}
	_, access, receipt, err := first.RequestOriginalAccess(
		caseRecord.ID, securityActor, "persist across restart for audit")
	if err != nil {
		t.Fatalf("original access before restart: %v", err)
	}

	second, err := service.New(directory)
	if err != nil {
		t.Fatalf("reopen service: %v", err)
	}
	restored, err := second.GetCase(caseRecord.ID)
	if err != nil {
		t.Fatalf("restore case: %v", err)
	}
	if restored.PolicyVersion != caseRecord.PolicyVersion || restored.Status != domain.StatusRedacted {
		t.Fatalf("restored case state mismatch: policy=%s status=%s", restored.PolicyVersion, restored.Status)
	}
	if restored.Redaction == nil || !restored.Redaction.Success || len(restored.Redaction.Manifest.Regions) != 2 {
		t.Fatalf("restored redaction manifest invalid: %+v", restored.Redaction)
	}
	if len(restored.OriginalAccesses) != 1 || restored.OriginalAccesses[0].ID != access.ID ||
		restored.OriginalAccesses[0].ReceiptID != receipt.ID {
		t.Fatalf("restored original access mismatch: %+v", restored.OriginalAccesses)
	}

	permissionSnapshotFound := false
	for _, snapshot := range restored.History {
		if containsPermission(snapshot.Permissions, domain.PermRedactRun) {
			permissionSnapshotFound = true
		}
	}
	if !permissionSnapshotFound {
		t.Fatalf("history snapshots did not retain permission sets: %+v", restored.History)
	}

	receipts := second.ListReceipts()
	foundReceipt := false
	for _, item := range receipts {
		if item.ID == receipt.ID && item.RestorationReason == "persist across restart for audit" {
			foundReceipt = true
		}
	}
	if !foundReceipt {
		t.Fatalf("receipts were not restored: %#v", receipts)
	}

	_, call, err := second.InvokeModel(context.Background(), caseRecord.ID, "after-restart-mock", operatorActor)
	if err != nil {
		t.Fatalf("invoke model after restart: %v", err)
	}
	if call.Status != "succeeded" || call.RedactedSHA256 != restored.Redaction.Manifest.SafeSHA256 {
		t.Fatalf("post-restart model call mismatch: %+v", call)
	}
}
