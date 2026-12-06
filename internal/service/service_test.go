package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"memorytrace/internal/domain"
	"memorytrace/internal/store"
)

var testNow = time.Date(2026, 12, 7, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))

func newTestService(t *testing.T) (*Service, *MockClock, string) {
	t.Helper()
	dir := t.TempDir()
	clock := NewMockClock(testNow)
	svc, err := New(clock, store.New(dir))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	added, err := svc.SeedMock()
	if err != nil {
		t.Fatalf("SeedMock: %v", err)
	}
	if added != 7 {
		t.Fatalf("seed added=%d, want 7", added)
	}
	return svc, clock, dir
}

func mustGenerate(t *testing.T, svc *Service, question, caller string) *domain.Answer {
	t.Helper()
	result, err := svc.Generate(GenerateRequest{Question: question, Caller: caller, LeaseTTL: 2 * time.Hour})
	if err != nil {
		t.Fatalf("Generate(%q): %v", question, err)
	}
	return result.Answer
}

func TestGenerateBindsMemoryToEachSentenceAndSurfacesConflict(t *testing.T) {
	svc, _, _ := newTestService(t)
	answer := mustGenerate(t, svc, "退款期限是几天？", "alice")

	if len(answer.Sentences) != 2 {
		t.Fatalf("sentences=%d, want 2 conflict candidates", len(answer.Sentences))
	}
	if len(answer.Conflicts) != 1 || answer.Conflicts[0].Group != "refund-window" {
		t.Fatalf("conflict metadata missing: %+v", answer.Conflicts)
	}
	seen := map[string]bool{}
	for _, sentence := range answer.Sentences {
		if len(sentence.Bindings) != 1 {
			t.Fatalf("sentence %s bindings=%d, want 1", sentence.ID, len(sentence.Bindings))
		}
		binding := sentence.Bindings[0]
		if binding.SentenceID != sentence.ID || binding.SegmentIndex != sentence.SegmentIndex {
			t.Fatalf("binding does not identify segment: %+v", binding)
		}
		if strings.TrimSpace(binding.Reason) == "" || binding.Score <= 0 {
			t.Fatalf("adoption reason/score missing: %+v", binding)
		}
		if binding.AffectedSpan.End <= binding.AffectedSpan.Start {
			t.Fatalf("affected span not recorded: %+v", binding.AffectedSpan)
		}
		seen[binding.MemoryID] = true
		trace, err := svc.TraceSentence(answer.ID, sentence.ID)
		if err != nil {
			t.Fatalf("TraceSentence: %v", err)
		}
		if !trace.Valid || len(trace.Influences) != 1 {
			t.Fatalf("trace not valid or missing influence: %+v", trace)
		}
		if trace.Influences[0].MemoryID != binding.MemoryID {
			t.Fatalf("influence memory mismatch: %+v", trace.Influences[0])
		}
	}
	if !seen["MEM-REFUND-7"] || !seen["MEM-REFUND-14"] {
		t.Fatalf("both conflicting memories must stay explicit: %+v", seen)
	}
	if answer.LeaseID == "" {
		t.Fatal("answer lease not assigned")
	}
	lease := svc.Leases()
	found := false
	for _, item := range lease {
		if item.ID == answer.LeaseID {
			found = true
			if item.Holder != "alice" || item.Resource != answer.Resource || !item.ActiveAt(testNow) {
				t.Fatalf("lease not bound to caller/resource: %+v", item)
			}
		}
	}
	if !found {
		t.Fatalf("lease %s missing", answer.LeaseID)
	}
	recall := svc.Recall("退款期限是几天？")
	if len(recall.Hits) != 2 || len(recall.Conflicts) != 1 {
		t.Fatalf("explicit recall did not surface conflict: %+v", recall)
	}
}

func TestStepwiseReviewChoosesOneConflictCandidateAndRejectsSibling(t *testing.T) {
	svc, _, _ := newTestService(t)
	answer := mustGenerate(t, svc, "退款期限是几天？", "alice")
	if _, err := svc.StartReview(answer.ID, "reviewer-1"); err != nil {
		t.Fatalf("StartReview: %v", err)
	}
	progress, err := svc.ReviewProgress(answer.ID)
	if err != nil {
		t.Fatalf("ReviewProgress: %v", err)
	}
	if progress.NextSentenceID != answer.Sentences[0].ID || progress.Pending != 2 {
		t.Fatalf("unexpected initial progress: %+v", progress)
	}
	if _, err := svc.ReviewSentence(answer.ID, answer.Sentences[1].ID, ReviewDecisionRequest{
		Decision: "confirm", Actor: "reviewer-1",
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("out-of-order confirm err=%v, want conflict", err)
	}
	result, err := svc.ReviewSentence(answer.ID, answer.Sentences[0].ID, ReviewDecisionRequest{
		Decision: "confirm", Actor: "reviewer-1", Reason: "采用门户公告",
	})
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if result.Progress.Confirmed != 1 || result.Progress.Rejected != 1 || result.Progress.Pending != 0 {
		t.Fatalf("conflict not resolved: %+v", result.Progress)
	}
	if result.Answer.Status != domain.AnswerConfirmed {
		t.Fatalf("answer status=%s, want confirmed", result.Answer.Status)
	}
	rejected := result.Answer.Sentences[1]
	if rejected.Status != domain.SentenceRejected || rejected.RejectedBy != "system:conflict" {
		t.Fatalf("sibling not explicitly rejected: %+v", rejected)
	}
	if !strings.Contains(rejected.RejectReason, result.Answer.Sentences[0].ID) {
		t.Fatalf("sibling rejection reason does not name the chosen sentence: %q", rejected.RejectReason)
	}
	trace, err := svc.TraceSentenceByID(rejected.ID)
	if err != nil {
		t.Fatalf("trace rejected: %v", err)
	}
	if len(trace.ReviewEvents) < 1 || trace.ReviewEvents[0].Action != "auto_reject_conflict" {
		t.Fatalf("auto rejection event missing: %+v", trace.ReviewEvents)
	}
}

func TestRejectThenConfirmOtherConflictCandidate(t *testing.T) {
	svc, _, _ := newTestService(t)
	answer := mustGenerate(t, svc, "退款期限是几天？", "alice")
	if _, err := svc.StartReview(answer.ID, "reviewer-2"); err != nil {
		t.Fatalf("StartReview: %v", err)
	}
	if _, err := svc.ReviewSentence(answer.ID, answer.Sentences[0].ID, ReviewDecisionRequest{
		Decision: "reject", Actor: "reviewer-2", Reason: "门户公告过期",
	}); err != nil {
		t.Fatalf("reject first: %v", err)
	}
	progress, _ := svc.ReviewProgress(answer.ID)
	if progress.Pending != 1 || progress.NextSentenceID != answer.Sentences[1].ID {
		t.Fatalf("second candidate should become next: %+v", progress)
	}
	result, err := svc.ReviewSentence(answer.ID, answer.Sentences[1].ID, ReviewDecisionRequest{
		Decision: "confirm", Actor: "reviewer-2", Reason: "手册仍生效",
	})
	if err != nil {
		t.Fatalf("confirm second: %v", err)
	}
	if result.Answer.Status != domain.AnswerConfirmed {
		t.Fatalf("answer not confirmed after rejecting the other candidate: %+v", result.Answer)
	}
	conflict := result.Answer.Conflicts[0]
	if conflict.ResolvedMemoryID != "MEM-REFUND-7" {
		t.Fatalf("conflict resolution not recorded: %+v", conflict)
	}
}

func TestRevocationInvalidatesConclusionsAndPreventsHiddenRecall(t *testing.T) {
	svc, _, _ := newTestService(t)
	answer := mustGenerate(t, svc, "退款期限是几天？", "alice")
	if _, err := svc.StartReview(answer.ID, "reviewer-3"); err != nil {
		t.Fatalf("StartReview: %v", err)
	}
	confirmed, err := svc.ReviewSentence(answer.ID, answer.Sentences[0].ID, ReviewDecisionRequest{
		Decision: "confirm", Actor: "reviewer-3",
	})
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	confirmedSentenceID := confirmed.Sentence.ID
	revokedMemoryID := confirmed.Sentence.Bindings[0].MemoryID

	revoked, err := svc.RevokeMemory(revokedMemoryID, "admin", "用户撤回该记忆")
	if err != nil {
		t.Fatalf("RevokeMemory: %v", err)
	}
	if revoked.Invalidated != 1 || len(revoked.AffectedAnswerIDs) != 1 {
		t.Fatalf("revocation blast radius wrong: %+v", revoked)
	}
	updated, ok := svc.Answer(answer.ID)
	if !ok {
		t.Fatal("answer disappeared")
	}
	if updated.Status != domain.AnswerInvalidated {
		t.Fatalf("answer status=%s, want invalidated", updated.Status)
	}
	trace, err := svc.TraceSentenceByID(confirmedSentenceID)
	if err != nil {
		t.Fatalf("trace: %v", err)
	}
	if trace.Valid || !strings.Contains(trace.InvalidReason, "revoked") {
		t.Fatalf("trace must be invalid after revocation: %+v", trace)
	}
	if len(trace.Bindings) != 1 || trace.Bindings[0].Memory.Status != domain.MemoryRevoked {
		t.Fatalf("historical binding/memory status not retained: %+v", trace.Bindings)
	}

	recall := svc.Recall("退款期限是几天？")
	if len(recall.Hits) != 1 || recall.Hits[0].Memory.ID == revokedMemoryID {
		t.Fatalf("revoked memory still recalled: %+v", recall)
	}
	foundExclusion := false
	for _, item := range recall.Excluded {
		if item.MemoryID == revokedMemoryID && item.Reason == "memory_revoked" {
			foundExclusion = true
		}
	}
	if !foundExclusion {
		t.Fatalf("revocation exclusion missing: %+v", recall.Excluded)
	}

	replacement := mustGenerate(t, svc, "退款期限是几天？", "alice")
	if len(replacement.Sentences) != 1 || len(replacement.Conflicts) != 0 {
		t.Fatalf("new answer used revoked memory or hid conflict: %+v", replacement)
	}
	if replacement.Sentences[0].Bindings[0].MemoryID == revokedMemoryID {
		t.Fatal("revoked memory leaked into new answer")
	}

	remaining := replacement.Sentences[0].Bindings[0].MemoryID
	if _, err := svc.RevokeMemory(remaining, "admin", "剩余记忆也撤回"); err != nil {
		t.Fatalf("revoke remaining: %v", err)
	}
	if _, err := svc.Generate(GenerateRequest{Question: "退款期限是几天？", Caller: "alice"}); !errors.Is(err, ErrNoValidMemory) {
		t.Fatalf("generation err=%v, want ErrNoValidMemory", err)
	}
	recall = svc.Recall("退款期限是几天？")
	if len(recall.Hits) != 0 {
		t.Fatalf("revoked memories were silently recalled: %+v", recall)
	}
}

func TestSourceDeletionRegeneratesAndPreservesLeaseCallerAndStatus(t *testing.T) {
	svc, _, dir := newTestService(t)
	answer := mustGenerate(t, svc, "退款期限是几天？", "alice")
	if _, err := svc.StartReview(answer.ID, "reviewer-4"); err != nil {
		t.Fatalf("StartReview: %v", err)
	}
	reviewed, err := svc.ReviewSentence(answer.ID, answer.Sentences[0].ID, ReviewDecisionRequest{
		Decision: "confirm", Actor: "reviewer-4", Reason: "采用门户公告",
	})
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	originalLeaseID := reviewed.Answer.LeaseID
	originalCaller := reviewed.Answer.Caller

	result, err := svc.DeleteSource("SRC-PORTAL", SourceDeleteRequest{
		Actor: "ops", Reason: "门户公告下线", Caller: "operator-7",
	})
	if err != nil {
		t.Fatalf("DeleteSource: %v", err)
	}
	if len(result.ArchiveIDs) != 1 || len(result.RunIDs) != 1 || result.ConflictPending != 1 {
		t.Fatalf("source deletion result wrong: %+v", result)
	}
	if result.Leases[0].LeaseID != originalLeaseID || result.Leases[0].Holder != originalCaller {
		t.Fatalf("lease identity not preserved: %+v", result.Leases[0])
	}
	updated, ok := svc.Answer(answer.ID)
	if !ok {
		t.Fatal("answer missing after source deletion")
	}
	if updated.Status != domain.AnswerNeedsReview || updated.LeaseID != originalLeaseID {
		t.Fatalf("answer status/lease not preserved: %+v", updated)
	}
	regenerated := updated.Sentences[0]
	if regenerated.Status != domain.SentencePending || regenerated.ProcessingState != domain.ProcessingNeedsReview {
		t.Fatalf("regenerated sentence state wrong: %+v", regenerated)
	}
	if len(regenerated.Bindings) != 0 {
		t.Fatalf("conflicting replacement must not be silently bound: %+v", regenerated.Bindings)
	}
	if !strings.Contains(regenerated.Text, "相似但冲突") || !strings.Contains(regenerated.Text, "MEM-REFUND-7") {
		t.Fatalf("regenerated text does not expose conflict: %q", regenerated.Text)
	}
	regs := svc.Regenerations()
	if len(regs) != 1 {
		t.Fatalf("regeneration runs=%d, want 1", len(regs))
	}
	run := regs[0]
	if run.Caller != originalCaller || run.RequestedBy != "ops" {
		t.Fatalf("caller preservation wrong: %+v", run)
	}
	if run.LeaseID != originalLeaseID || run.LeaseStatus != string(domain.LeaseActive) {
		t.Fatalf("run lease snapshot wrong: %+v", run)
	}
	if run.OldProcessingState != domain.ProcessingConfirmed || !run.ConflictDetected {
		t.Fatalf("old state/conflict not retained: %+v", run)
	}
	if !strings.Contains(run.OldText, "14") || !strings.Contains(run.NewText, "冲突") {
		t.Fatalf("run old/new text wrong: %+v", run)
	}
	archives := svc.Archives()
	if len(archives) != 1 {
		t.Fatalf("archives=%d, want 1", len(archives))
	}
	archive := archives[0]
	if archive.LeaseID != originalLeaseID || archive.LeaseHolder != originalCaller {
		t.Fatalf("archive lease snapshot wrong: %+v", archive)
	}
	if archive.Dedupe.SentencesBefore != 2 || archive.Dedupe.BindingsBefore != 2 {
		t.Fatalf("archive dedupe counts wrong: %+v", archive.Dedupe)
	}

	if _, err := svc.SelectMemory(answer.ID, regenerated.ID, SelectMemoryRequest{
		MemoryID: "MEM-SHIP-48", Actor: "reviewer-5",
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("non-candidate selection err=%v, want conflict", err)
	}
	selected, err := svc.SelectMemory(answer.ID, regenerated.ID, SelectMemoryRequest{
		MemoryID: "MEM-REFUND-7", Actor: "reviewer-5", Reason: "手册优先",
	})
	if err != nil {
		t.Fatalf("SelectMemory: %v", err)
	}
	if selected.Sentence.Status != domain.SentencePending || len(selected.Sentence.Bindings) != 1 {
		t.Fatalf("selection not bound: %+v", selected.Sentence)
	}
	if selected.Sentence.Bindings[0].MemoryID != "MEM-REFUND-7" {
		t.Fatalf("wrong selected memory: %+v", selected.Sentence.Bindings)
	}

	reloaded, err := New(NewMockClock(testNow), store.New(dir))
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	rawLoaded, ok := reloaded.Answer(answer.ID)
	if !ok {
		t.Fatal("reloaded answer missing")
	}
	if len(rawLoaded.Sentences) != 2 || len(reloaded.Archives()) != 1 || len(reloaded.Regenerations()) != 1 {
		t.Fatalf("reload lost source deletion history: %+v", rawLoaded)
	}
	if _, ok := reloaded.Source("SRC-PORTAL"); !ok {
		t.Fatal("deleted source history missing after reload")
	}
}

func TestManualDeleteArchivesDedupedAnswerAndReleasesLease(t *testing.T) {
	svc, _, dir := newTestService(t)
	answer := mustGenerate(t, svc, "多久发货？", "bob")
	if len(answer.Sentences) != 1 {
		t.Fatalf("shipping answer sentences=%d, want 1", len(answer.Sentences))
	}
	leaseID := answer.LeaseID
	deleted, err := svc.DeleteAnswer(answer.ID, "admin", "人工删除旧答案")
	if err != nil {
		t.Fatalf("DeleteAnswer: %v", err)
	}
	if deleted.Archive == nil || !deleted.Released {
		t.Fatalf("delete did not archive/release: %+v", deleted)
	}
	if deleted.Archive.Reason != "人工删除旧答案" || deleted.Archive.Caller != "admin" {
		t.Fatalf("archive reason/caller wrong: %+v", deleted.Archive)
	}
	if deleted.Archive.Dedupe.BindingsBefore != deleted.Archive.Dedupe.BindingsAfter {
		t.Fatalf("unexpected dedupe change: %+v", deleted.Archive.Dedupe)
	}
	if _, ok := svc.Answer(answer.ID); ok {
		t.Fatal("deleted answer still active")
	}
	if deleted.Lease == nil || deleted.Lease.Status != domain.LeaseReleased {
		t.Fatalf("lease not released: %+v", deleted.Lease)
	}
	reloaded, err := New(NewMockClock(testNow), store.New(dir))
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if _, ok := reloaded.Answer(answer.ID); ok {
		t.Fatal("deleted answer came back after reload")
	}
	if len(reloaded.Archives()) != 1 {
		t.Fatalf("archive not persisted: %+v", reloaded.Archives())
	}
	leases := reloaded.Leases()
	found := false
	for _, lease := range leases {
		if lease.ID == leaseID && lease.Status == domain.LeaseReleased {
			found = true
		}
	}
	if !found {
		t.Fatal("released lease state not persisted")
	}
}

func TestDedupeRemovesDuplicateSentenceAndBinding(t *testing.T) {
	binding := domain.Binding{
		ID:         "B-1",
		SentenceID: "S-1",
		MemoryID:   "M-1",
		SourceID:   "SRC-1",
		Reason:     "same reason",
	}
	sentence := domain.Sentence{
		ID:           "S-1",
		SegmentIndex: 0,
		Text:         "same text",
		Status:       domain.SentenceConfirmed,
		Bindings:     []domain.Binding{binding, binding},
	}
	duplicateSentence := sentence
	duplicateSentence.ID = "S-2"
	answer := domain.Answer{
		ID:        "A-1",
		Sentences: []domain.Sentence{sentence, duplicateSentence},
	}
	deduped, report := dedupeAnswer(answer)
	if len(deduped.Sentences) != 1 {
		t.Fatalf("duplicate sentence not removed: %+v", deduped.Sentences)
	}
	if len(deduped.Sentences[0].Bindings) != 1 {
		t.Fatalf("duplicate binding not removed: %+v", deduped.Sentences[0].Bindings)
	}
	if report.SentencesBefore != 2 || report.SentencesAfter != 1 {
		t.Fatalf("sentence dedupe report wrong: %+v", report)
	}
	if report.BindingsBefore != 4 || report.BindingsAfter != 1 {
		t.Fatalf("binding dedupe report wrong: %+v", report)
	}
}

func TestSourceDeletionUsesSafeReplacementAndPreservesContext(t *testing.T) {
	svc, _, _ := newTestService(t)
	replacement, err := svc.AddMemory("ops", AddMemoryRequest{
		SourceID:      "SRC-SUPPORT",
		Topic:         "shipping-time",
		Content:       "订单付款后 48 小时内发货。",
		Keywords:      []string{"物流时效"},
		AdoptedReason: "客服记录独立确认",
		Version:       1,
	})
	if err != nil {
		t.Fatalf("AddMemory: %v", err)
	}
	answer := mustGenerate(t, svc, "多久发货？", "bob")
	if len(answer.Sentences) != 1 || answer.Sentences[0].Bindings[0].MemoryID != "MEM-SHIP-48" {
		t.Fatalf("shipping answer did not use the handbook memory: %+v", answer)
	}
	originalLeaseID := answer.LeaseID
	result, err := svc.DeleteSource("SRC-HANDBOOK", SourceDeleteRequest{
		Actor: "ops", Reason: "手册下线", Caller: "operator",
	})
	if err != nil {
		t.Fatalf("DeleteSource: %v", err)
	}
	if result.Regenerated != 1 || result.ConflictPending != 0 || result.NoReplacement != 0 {
		t.Fatalf("safe replacement not regenerated: %+v", result)
	}
	updated, ok := svc.Answer(answer.ID)
	if !ok {
		t.Fatal("answer missing")
	}
	regenerated := updated.Sentences[0]
	if regenerated.Status != domain.SentencePending || len(regenerated.Bindings) != 1 {
		t.Fatalf("replacement binding wrong: %+v", regenerated)
	}
	if regenerated.Bindings[0].MemoryID != replacement.ID {
		t.Fatalf("replacement memory=%s, want %s", regenerated.Bindings[0].MemoryID, replacement.ID)
	}
	if regenerated.Caller != "bob" || updated.Caller != "bob" {
		t.Fatalf("caller not preserved: sentence=%q answer=%q", regenerated.Caller, updated.Caller)
	}
	if updated.LeaseID != originalLeaseID {
		t.Fatalf("lease not preserved: %s -> %s", originalLeaseID, updated.LeaseID)
	}
	runs := svc.Regenerations()
	if len(runs) != 1 || runs[0].Status != "completed" || !strings.Contains(runs[0].NewText, "48") {
		t.Fatalf("completed regeneration run wrong: %+v", runs)
	}
	if runs[0].Caller != "bob" || runs[0].RequestedBy != "ops" || runs[0].LeaseID != originalLeaseID {
		t.Fatalf("run context not preserved: %+v", runs[0])
	}
	if _, err := svc.StartReview(answer.ID, "reviewer"); err != nil {
		t.Fatalf("StartReview after safe regeneration: %v", err)
	}
	final, err := svc.ReviewSentence(answer.ID, regenerated.ID, ReviewDecisionRequest{
		Decision: "confirm", Actor: "reviewer", Reason: "确认替代来源",
	})
	if err != nil || final.Answer.Status != domain.AnswerConfirmed {
		t.Fatalf("confirm safe replacement: err=%v answer=%+v", err, final)
	}
}
