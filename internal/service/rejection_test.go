package service_test

import (
	"errors"
	"testing"

	"memoryreview/internal/domain"
	"memoryreview/internal/service"
)

func TestRejectionInvalidatesRelatedCandidatesAndQuarantinesAll(t *testing.T) {
	svc := newService(t)
	baseInput := candidate("focus_schedule", "Prefers morning focus")
	baseItem := mustSubmit(t, svc, baseInput)
	mustApprove(t, svc, baseItem.ID, "base-reviewer", "base accepted", testNow)

	rejected := candidate("focus_schedule", "Prefers late-night focus")
	rejectedItem := mustSubmit(t, svc, rejected)
	siblingOne := candidate("focus_schedule", "Prefers afternoon focus")
	siblingOneItem := mustSubmit(t, svc, siblingOne)
	siblingTwo := candidate("focus_schedule", "Prefers flexible focus hours")
	siblingTwoItem := mustSubmit(t, svc, siblingTwo)
	unrelated := candidate("notification_style", "Prefers quiet notifications")
	unrelatedItem := mustSubmit(t, svc, unrelated)

	result := mustReject(t, svc, rejectedItem.ID, "reject-reviewer", "source not trustworthy enough")
	if len(result.Quarantined) != 3 {
		t.Fatalf("expected all related candidates in quarantine, got %+v", result.Quarantined)
	}
	if len(result.InvalidatedIDs) != 2 {
		t.Fatalf("expected two sibling invalidations, got %+v", result.InvalidatedIDs)
	}
	if result.Candidate.Status != domain.CandidateRejected {
		t.Fatalf("decision candidate state = %s", result.Candidate.Status)
	}
	if result.Memory == nil || result.Memory.Version != 1 || result.Memory.Content != baseInput.Content {
		t.Fatalf("rejection must not replace active memory: %+v", result.Memory)
	}

	for _, id := range []string{siblingOneItem.ID, siblingTwoItem.ID} {
		item, err := svc.Review(id)
		if err != nil {
			t.Fatalf("read sibling %s: %v", id, err)
		}
		if item.Status != domain.CandidateInvalidated || item.QuarantineID == "" {
			t.Fatalf("related candidate was not invalidated and quarantined: %+v", item)
		}
	}
	if item, err := svc.Review(unrelatedItem.ID); err != nil || item.Status != domain.CandidatePending {
		t.Fatalf("unrelated candidate should remain pending: %+v, %v", item, err)
	}

	for _, item := range result.Quarantined {
		if item.Source.Kind == "" || item.Purpose == "" {
			t.Fatalf("quarantine hides source or purpose: %+v", item)
		}
		if item.DiffScope.BaselineVersion != 1 || item.DiffScope.BaselineContent != baseInput.Content {
			t.Fatalf("quarantine diff baseline is wrong: %+v", item.DiffScope)
		}
		if len(item.DiffScope.ChangedFields) == 0 {
			t.Fatalf("quarantine diff fields are empty: %+v", item.DiffScope)
		}
		if item.Status != domain.QuarantineNeedsVerification {
			t.Fatalf("quarantine should need verification: %+v", item)
		}
	}

	first := result.Quarantined[0]
	partial, err := svc.VerifyQuarantine(first.ID, service.VerificationInput{
		ReviewerID:     "verifier-1",
		SourceVerified: true,
		Note:           "source matches the original message",
	})
	if err != nil {
		t.Fatalf("verify source: %v", err)
	}
	if partial.Status != domain.QuarantineNeedsVerification || !partial.SourceVerified || partial.DiffVerified {
		t.Fatalf("partial verification state is wrong: %+v", partial)
	}
	verified, err := svc.VerifyQuarantine(first.ID, service.VerificationInput{
		ReviewerID:   "verifier-2",
		DiffVerified: true,
		Note:         "diff is limited to focus timing",
	})
	if err != nil {
		t.Fatalf("verify diff: %v", err)
	}
	if verified.Status != domain.QuarantineVerified || !verified.SourceVerified || !verified.DiffVerified {
		t.Fatalf("complete verification state is wrong: %+v", verified)
	}
	if verified.VerifiedAt.IsZero() {
		t.Fatal("verified timestamp was not recorded")
	}

	if _, err := svc.Decide(rejectedItem.ID, service.DecisionInput{
		ReviewerID: "again",
		Decision:   domain.DecisionReject,
		Comment:    "duplicate reject",
	}); !errors.Is(err, service.ErrConflict) {
		t.Fatalf("repeated rejection should conflict, got %v", err)
	}

	foundArchive := false
	for _, record := range svc.ArchiveRecords() {
		if record.RecordType == "review_decision" && record.CandidateID == rejectedItem.ID &&
			record.Reason == "review_rejected" {
			foundArchive = true
		}
	}
	if !foundArchive {
		t.Fatal("rejection decision was not archived")
	}
}

func TestRejectionInitiatesQuarantineForFuzzyMock(t *testing.T) {
	svc := newService(t)
	fuzzy, err := svc.IngestMock("", nil)
	if err != nil {
		t.Fatalf("ingest fuzzy mock: %v", err)
	}
	if !fuzzy.Ambiguous || fuzzy.Queue != domain.QueueMedium {
		t.Fatalf("fuzzy mock was not routed for review: %+v", fuzzy)
	}
	result := mustReject(t, svc, fuzzy.ID, "reviewer", "fuzzy source cannot be trusted yet")
	if len(result.Quarantined) != 1 {
		t.Fatalf("expected one quarantine item, got %+v", result.Quarantined)
	}
	item := result.Quarantined[0]
	if item.Source.Ref == "" || item.Purpose == "" || item.DiffScope.Kind != "initial_preference" {
		t.Fatalf("fuzzy quarantine lacks provenance or diff: %+v", item)
	}
}
