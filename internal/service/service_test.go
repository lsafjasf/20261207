package service_test

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"memoryreview/internal/domain"
	"memoryreview/internal/service"
)

var testNow = time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)

func fixedClock() time.Time { return testNow }

func newService(t *testing.T) *service.Service {
	t.Helper()
	svc, err := service.New(t.TempDir(), service.WithClock(fixedClock))
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	return svc
}

func candidate(key, content string) service.CandidateInput {
	return service.CandidateInput{
		UserID:    "user-1",
		MemoryKey: key,
		Content:   content,
		Source: domain.SourceRef{
			Kind:    "chat",
			Ref:     "message-1",
			Excerpt: content,
		},
		Purpose: "personalize future recommendations",
	}
}

func mustSubmit(t *testing.T, svc *service.Service, input service.CandidateInput) service.ReviewItem {
	t.Helper()
	item, err := svc.Submit(input)
	if err != nil {
		t.Fatalf("submit candidate: %v", err)
	}
	return item
}

func mustApprove(t *testing.T, svc *service.Service, id, reviewer, comment string, expires time.Time) service.DecisionResult {
	t.Helper()
	result, err := svc.Decide(id, service.DecisionInput{
		ReviewerID: reviewer,
		Decision:   domain.DecisionApprove,
		Comment:    comment,
		ExpiresAt:  expires,
	})
	if err != nil {
		t.Fatalf("approve candidate: %v", err)
	}
	return result
}

func mustReject(t *testing.T, svc *service.Service, id, reviewer, comment string) service.DecisionResult {
	t.Helper()
	result, err := svc.Decide(id, service.DecisionInput{
		ReviewerID: reviewer,
		Decision:   domain.DecisionReject,
		Comment:    comment,
	})
	if err != nil {
		t.Fatalf("reject candidate: %v", err)
	}
	return result
}

func TestCandidateRoutingAndProvenance(t *testing.T) {
	svc := newService(t)

	low := candidate("summary_style", "Prefers concise summaries")
	low.Sensitivity = domain.SensitivityLow
	lowItem := mustSubmit(t, svc, low)
	if lowItem.Queue != domain.QueueLow || lowItem.Sensitivity != domain.SensitivityLow {
		t.Fatalf("low candidate routed incorrectly: %+v", lowItem)
	}

	high := candidate("health_allergy", "Peanut allergy, severity needs confirmation")
	highItem := mustSubmit(t, svc, high)
	if highItem.Queue != domain.QueueHigh || highItem.Sensitivity != domain.SensitivityHigh {
		t.Fatalf("high candidate routed incorrectly: %+v", highItem)
	}

	medium := candidate("theme", "Usually prefers a dark theme")
	mediumItem := mustSubmit(t, svc, medium)
	if mediumItem.Queue != domain.QueueMedium || mediumItem.Sensitivity != domain.SensitivityMedium {
		t.Fatalf("medium candidate routed incorrectly: %+v", mediumItem)
	}

	if highItem.Source.Kind != "chat" || highItem.Purpose == "" {
		t.Fatalf("review response hides source or purpose: %+v", highItem)
	}
	if got := svc.Reviews("high", "pending"); len(got) != 1 || got[0].ID != highItem.ID {
		t.Fatalf("high queue filter returned %+v", got)
	}
	review, err := svc.Review(highItem.ID)
	if err != nil {
		t.Fatalf("read review item: %v", err)
	}
	if review.Source.Ref != "message-1" || review.Purpose == "" {
		t.Fatalf("review item hides source or purpose: %+v", review)
	}
}

func TestApprovalArchivesPreviousReviewAndValidity(t *testing.T) {
	svc := newService(t)
	oldExpiry := testNow.Add(24 * time.Hour)
	newExpiry := testNow.Add(48 * time.Hour)

	first := candidate("focus_schedule", "Prefers focused work in the morning")
	first.ProposedExpiresAt = oldExpiry
	firstItem := mustSubmit(t, svc, first)
	firstResult := mustApprove(t, svc, firstItem.ID, "reviewer-old", "original comment", oldExpiry)
	if firstResult.Memory == nil || firstResult.Memory.Version != 1 {
		t.Fatalf("first memory is not version 1: %+v", firstResult.Memory)
	}

	second := candidate("focus_schedule", "Prefers focused work in the evening")
	second.ProposedExpiresAt = newExpiry
	secondItem := mustSubmit(t, svc, second)
	secondResult := mustApprove(t, svc, secondItem.ID, "reviewer-new", "new comment", newExpiry)
	if secondResult.Memory == nil || secondResult.Memory.Version != 2 {
		t.Fatalf("replacement memory is not version 2: %+v", secondResult.Memory)
	}

	var archivedOld *domain.ArchiveRecord
	for _, record := range svc.ArchiveRecords() {
		if record.RecordType == "memory_version" && record.Version == 1 {
			copy := record
			archivedOld = &copy
		}
	}
	if archivedOld == nil {
		t.Fatal("superseded memory version was not archived")
	}
	if archivedOld.PreviousReviewComment != "original comment" {
		t.Fatalf("previous review comment not preserved: %+v", archivedOld)
	}
	if archivedOld.PreservedReviewComment != "original comment" {
		t.Fatalf("preserved review comment alias missing: %+v", archivedOld)
	}
	if !archivedOld.PreviousExpiresAt.Equal(oldExpiry) {
		t.Fatalf("previous validity not preserved: %+v", archivedOld)
	}
	if archivedOld.Memory == nil || archivedOld.Memory.Review.Comment != "original comment" ||
		!archivedOld.Memory.ExpiresAt.Equal(oldExpiry) {
		t.Fatalf("complete old memory was not archived: %+v", archivedOld.Memory)
	}

	_, archivePath := svc.DataPaths()
	raw, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatalf("read archive JSON: %v", err)
	}
	text := string(raw)
	for _, fragment := range []string{
		`"previous_review_comment"`,
		`"previous_expires_at"`,
		`"preserved_review_comment"`,
		`"preserved_expires_at"`,
		`"original comment"`,
	} {
		if !strings.Contains(text, fragment) {
			t.Fatalf("archive JSON missing %s: %s", fragment, text)
		}
	}
}

func TestLifecycleValidationAndConflict(t *testing.T) {
	svc := newService(t)
	input := candidate("missing", "garbled")
	input.Purpose = ""
	if _, err := svc.Submit(input); !errors.Is(err, service.ErrInvalid) {
		t.Fatalf("missing purpose/source should be invalid, got %v", err)
	}
	input = candidate("bad_level", "some preference")
	input.Sensitivity = "world-readable"
	if _, err := svc.Submit(input); !errors.Is(err, service.ErrInvalid) {
		t.Fatalf("bad sensitivity should be invalid, got %v", err)
	}

	item := mustSubmit(t, svc, candidate("theme", "Prefers dark mode"))
	mustApprove(t, svc, item.ID, "r1", "accepted", time.Time{})
	_, err := svc.Decide(item.ID, service.DecisionInput{
		ReviewerID: "r2",
		Decision:   domain.DecisionApprove,
		Comment:    "duplicate",
	})
	if !errors.Is(err, service.ErrConflict) {
		t.Fatalf("duplicate decision should conflict, got %v", err)
	}
}
