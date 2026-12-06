package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"redaction-gateway/internal/domain"
	"redaction-gateway/internal/policy"
)

func TestRedactionBlockedAndPolicyRollbackPreserveState(t *testing.T) {
	t.Parallel()

	application, directory := newTestService(t)
	repository := application.Repository()
	createdAt := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	lenient := policy.Policy{
		Version:   "lenient-v1",
		Name:      "lenient personal-only snapshot",
		CreatedAt: createdAt,
		Purposes: map[domain.Purpose]policy.PurposeConfig{
			domain.PurposeModelTraining: {
				RequiredKinds: []domain.MaskKind{domain.KindPersonalInfo},
				AllowedKinds:  []domain.MaskKind{domain.KindPersonalInfo},
				Algorithm:     "solid-black-v1",
				MinConfidence: 0.80,
			},
		},
	}
	strict := policy.Policy{
		Version:   "strict-v2",
		Name:      "strict personal plus internal snapshot",
		CreatedAt: createdAt.Add(time.Hour),
		Purposes: map[domain.Purpose]policy.PurposeConfig{
			domain.PurposeModelTraining: {
				RequiredKinds: []domain.MaskKind{domain.KindPersonalInfo, domain.KindInternalID},
				AllowedKinds:  []domain.MaskKind{domain.KindPersonalInfo, domain.KindInternalID},
				Algorithm:     "solid-black-v1",
				MinConfidence: 0.90,
			},
		},
	}
	if err := repository.AddPolicy(lenient, false); err != nil {
		t.Fatalf("add lenient policy: %v", err)
	}
	if err := repository.AddPolicy(strict, true); err != nil {
		t.Fatalf("add strict policy: %v", err)
	}

	caseRecord := ingestFixture(t, application, personalOnlyFixture(t), domain.PurposeModelTraining, adminActor)
	if caseRecord.PolicyVersion != "strict-v2" {
		t.Fatalf("case pinned policy = %q", caseRecord.PolicyVersion)
	}
	caseRecord, err := application.Detect(context.Background(), caseRecord.ID, adminActor)
	if err != nil {
		t.Fatalf("detect personal-only fixture: %v", err)
	}
	if len(caseRecord.Regions) != 1 || caseRecord.Regions[0].Kind != domain.KindPersonalInfo {
		t.Fatalf("unexpected detected regions: %#v", caseRecord.Regions)
	}
	if _, err := application.ConfirmReview(caseRecord.ID, reviewerActor); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	caseRecord, err = application.Redact(context.Background(), caseRecord.ID, adminActor)
	if !errors.Is(err, domain.ErrRedactionBlocked) {
		t.Fatalf("redaction error = %v, want ErrRedactionBlocked", err)
	}
	if caseRecord.Status != domain.StatusBlocked || caseRecord.Redaction == nil || caseRecord.Redaction.Success {
		t.Fatalf("blocked state not persisted: status=%s redaction=%+v", caseRecord.Status, caseRecord.Redaction)
	}

	caseRecord, blockedCall, err := application.InvokeModel(context.Background(), caseRecord.ID, "mock", adminActor)
	if !errors.Is(err, domain.ErrRedactionBlocked) {
		t.Fatalf("model invocation error = %v, want blocked", err)
	}
	if blockedCall.Status != "blocked" || len(caseRecord.ModelCalls) != 1 {
		t.Fatalf("expected one blocked call, got call=%+v cases=%+v", blockedCall, caseRecord.ModelCalls)
	}

	if _, _, _, err := application.RollbackPolicy(viewerActor, "lenient-v1"); !errors.Is(err, domain.ErrPermissionDenied) {
		t.Fatalf("viewer rollback error = %v, want permission denied", err)
	}
	if application.ActivePolicy().Version != "strict-v2" {
		t.Fatal("denied rollback changed active policy")
	}

	from, to, receipt, err := application.RollbackPolicy(securityActor, "lenient-v1")
	if err != nil {
		t.Fatalf("security rollback: %v", err)
	}
	if from.Version != "strict-v2" || to.Version != "lenient-v1" || receipt.Decision != "applied" {
		t.Fatalf("unexpected rollback result: from=%s to=%s receipt=%+v", from.Version, to.Version, receipt)
	}

	refreshed, err := application.GetCase(caseRecord.ID)
	if err != nil {
		t.Fatalf("get case after rollback: %v", err)
	}
	if refreshed.PolicyVersion != "strict-v2" || refreshed.Status != domain.StatusBlocked || refreshed.Redaction.Success {
		t.Fatalf("rollback mutated blocked case: policy=%s status=%s redaction=%+v",
			refreshed.PolicyVersion, refreshed.Status, refreshed.Redaction)
	}

	_, secondBlocked, err := application.InvokeModel(context.Background(), caseRecord.ID, "mock", adminActor)
	if !errors.Is(err, domain.ErrRedactionBlocked) {
		t.Fatalf("retry after rollback error = %v, want still blocked", err)
	}
	if secondBlocked.Status != "blocked" {
		t.Fatalf("second call status = %q", secondBlocked.Status)
	}
	refreshed, _ = application.GetCase(caseRecord.ID)
	if len(refreshed.ModelCalls) != 2 {
		t.Fatalf("expected two immutable blocked calls, got %d", len(refreshed.ModelCalls))
	}
	for _, call := range refreshed.ModelCalls {
		if call.Status != "blocked" {
			t.Fatalf("blocked history contains non-blocked call: %+v", call)
		}
	}

	versions := make(map[string]bool)
	for _, policySnapshot := range application.Policies() {
		versions[policySnapshot.Version] = true
	}
	for _, version := range []string{"v1", "v2", "lenient-v1", "strict-v2"} {
		if !versions[version] {
			t.Fatalf("policy snapshot %s was removed by rollback", version)
		}
	}
	events := application.PolicyEvents()
	if len(events) != 1 || events[0].FromVersion != "strict-v2" || events[0].ToVersion != "lenient-v1" {
		t.Fatalf("policy rollback events = %+v", events)
	}

	receipts := readReceiptsFile(t, directory)
	counts := map[string]int{}
	for _, receipt := range receipts {
		counts[receipt.Type+":"+receipt.Decision]++
	}
	if counts["redaction_failed:blocked"] != 1 {
		t.Fatalf("redaction failure receipt count = %d", counts["redaction_failed:blocked"])
	}
	if counts["model_call_blocked:blocked"] != 2 {
		t.Fatalf("blocked model receipt count = %d receipts=%#v", counts["model_call_blocked:blocked"], receipts)
	}
	if counts["policy_rollback:applied"] != 1 || counts["policy_rollback:denied"] != 1 {
		t.Fatalf("rollback receipt counts unexpected: %#v", counts)
	}

	casesData, err := os.ReadFile(filepath.Join(directory, "cases.json"))
	if err != nil {
		t.Fatalf("read cases.json: %v", err)
	}
	var persistedCases []domain.Case
	if err := json.Unmarshal(casesData, &persistedCases); err != nil {
		t.Fatalf("parse cases.json: %v", err)
	}
	if len(persistedCases) != 1 || persistedCases[0].Status != domain.StatusBlocked {
		t.Fatalf("persisted case state not blocked: %#v", persistedCases)
	}
}
