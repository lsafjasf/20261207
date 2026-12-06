package service_test

import (
	"bytes"
	"errors"
	"testing"

	"redaction-gateway/internal/domain"
)

func TestOriginalAccessWritesOperatorReasonAndReceiptJSON(t *testing.T) {
	t.Parallel()

	application, directory := newTestService(t)
	fixture := sensitiveFixture(t)
	caseRecord := ingestFixture(t, application, fixture, domain.PurposeModelInference, operatorActor)
	reason := "restore original for regulatory review ticket T-2026-1207"

	returnedCase, access, receipt, err := application.RequestOriginalAccess(caseRecord.ID, operatorActor, reason)
	if err != nil {
		t.Fatalf("request original access: %v", err)
	}
	if access.Decision != "granted" || access.ReceiptID != receipt.ID || access.Actor.ID != operatorActor.ID {
		t.Fatalf("unexpected access/receipt linkage: access=%+v receipt=%+v", access, receipt)
	}
	if access.RestorationReason != reason {
		t.Fatalf("reason not retained: %q", access.RestorationReason)
	}
	if !containsPermission(access.Permissions, domain.PermOriginalAccess) {
		t.Fatalf("access permissions snapshot missing original:access: %v", access.Permissions)
	}
	if receipt.Operator.Role != domain.RoleOperator || receipt.RestorationReason != reason {
		t.Fatalf("receipt missing operator/reason: %+v", receipt)
	}

	receipts := readReceiptsFile(t, directory)
	var found *domain.Receipt
	for index := range receipts {
		if receipts[index].ID == receipt.ID {
			found = &receipts[index]
			break
		}
	}
	if found == nil {
		t.Fatalf("receipt %s was not delivered to receipts.json", receipt.ID)
	}
	if found.Decision != "granted" || found.AccessGrantID != access.ID || found.Checksum != caseRecord.OriginalSHA256 {
		t.Fatalf("persisted receipt mismatch: %+v", found)
	}

	_, openedAccess, originalData, err := application.OpenOriginal(caseRecord.ID, access.ID)
	if err != nil {
		t.Fatalf("open original with grant: %v", err)
	}
	if !bytes.Equal(originalData, fixture) {
		t.Fatal("downloaded original bytes differ from ingested image")
	}
	if openedAccess.LastDownloadedAt == nil || openedAccess.LastDownloadedAt.IsZero() {
		t.Fatal("download timestamp was not recorded")
	}
	if len(returnedCase.OriginalAccesses) != 1 {
		t.Fatalf("case did not retain access record: %+v", returnedCase.OriginalAccesses)
	}
}

func TestOriginalAccessDeniedAndMissingReason(t *testing.T) {
	t.Parallel()

	application, directory := newTestService(t)
	caseRecord := ingestFixture(t, application, sensitiveFixture(t), domain.PurposeModelInference, adminActor)

	_, access, receipt, err := application.RequestOriginalAccess(caseRecord.ID, viewerActor, "viewer wants original")
	if !errors.Is(err, domain.ErrPermissionDenied) {
		t.Fatalf("viewer access error = %v, want permission denied", err)
	}
	if access == nil || access.Decision != "denied" || receipt == nil || receipt.Decision != "denied" {
		t.Fatalf("denied access/receipt not recorded: access=%+v receipt=%+v", access, receipt)
	}
	receipts := readReceiptsFile(t, directory)
	foundDenied := false
	for _, item := range receipts {
		if item.Type == "original_image_access" && item.Decision == "denied" &&
			item.Operator.ID == viewerActor.ID && item.RestorationReason == "viewer wants original" {
			foundDenied = true
		}
	}
	if !foundDenied {
		t.Fatalf("denied original access receipt missing from JSON: %#v", receipts)
	}

	_, _, _, err = application.RequestOriginalAccess(caseRecord.ID, securityActor, "   ")
	if !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatalf("blank reason error = %v, want invalid request", err)
	}

	if _, _, _, err := application.OpenOriginal(caseRecord.ID, "access-does-not-exist"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown grant error = %v, want not found", err)
	}
}

func containsPermission(permissions []string, wanted string) bool {
	for _, permission := range permissions {
		if permission == wanted {
			return true
		}
	}
	return false
}
