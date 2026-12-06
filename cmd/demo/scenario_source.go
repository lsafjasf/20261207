package main

import (
	"errors"
	"fmt"
	"strings"

	"memorytrace/internal/domain"
	"memorytrace/internal/service"
	"memorytrace/internal/store"
)

func runSourceDeletionScenario(root string) bool {
	c := &checker{name: "source-deletion-regeneration"}
	svc, clock, dir, err := newScenario(root, "source-deletion")
	if err != nil {
		c.check("create scenario service", false)
		_ = c.report()
		return false
	}
	fmt.Printf("[state] %s\n", dir)
	generated, err := svc.Generate(service.GenerateRequest{
		Question: "退款期限是几天？", Caller: "alice",
	})
	c.check("generate refund answer", err == nil && generated != nil)
	if generated == nil {
		_ = c.report()
		return false
	}
	answer := generated.Answer
	if _, err := svc.StartReview(answer.ID, "reviewer-3"); err != nil {
		c.check("start review", false)
		_ = c.report()
		return false
	}
	reviewed, err := svc.ReviewSentence(answer.ID, answer.Sentences[0].ID, service.ReviewDecisionRequest{
		Decision: "confirm", Actor: "reviewer-3", Reason: "先采用门户公告",
	})
	c.check("confirm portal-backed conclusion", err == nil)
	if reviewed == nil || len(reviewed.Sentence.Bindings) == 0 {
		_ = c.report()
		return false
	}
	firstBinding := reviewed.Sentence.Bindings[0]
	c.check("confirmed sentence uses the portal memory", firstBinding.MemoryID == "MEM-REFUND-14")
	originalLeaseID := reviewed.Answer.LeaseID
	originalCaller := reviewed.Answer.Caller
	originalText := reviewed.Sentence.Text

	deleted, err := svc.DeleteSource("SRC-PORTAL", service.SourceDeleteRequest{
		Actor: "ops", Reason: "门户公告下线", Caller: "operator-7",
	})
	c.check("source deletion succeeds", err == nil)
	c.check("one answer is archived", deleted != nil && len(deleted.ArchiveIDs) == 1)
	c.check("one sentence is regenerated", deleted != nil && len(deleted.RunIDs) == 1)
	c.check("conflicting replacement is not adopted silently", deleted != nil && deleted.ConflictPending == 1)
	c.check("lease identity is preserved", deleted != nil && len(deleted.Leases) == 1 &&
		deleted.Leases[0].LeaseID == originalLeaseID && deleted.Leases[0].Holder == originalCaller)

	updated, ok := svc.Answer(answer.ID)
	c.check("answer remains active for review", ok && updated.Status == domain.AnswerNeedsReview)
	if ok {
		regenerated := updated.Sentences[0]
		fmt.Printf("[regenerated] %s old=%q new=%q\n", regenerated.ID, originalText, regenerated.Text)
		c.check("regenerated sentence is pending", regenerated.Status == domain.SentencePending)
		c.check("regenerated sentence has no silent binding", len(regenerated.Bindings) == 0)
		c.check("regenerated text exposes the conflict", strings.Contains(regenerated.Text, "相似但冲突") &&
			strings.Contains(regenerated.Text, "MEM-REFUND-7"))
		runs := svc.Regenerations()
		c.check("regeneration run is recorded", len(runs) == 1)
		if len(runs) == 1 {
			run := runs[0]
			c.check("run preserves original caller", run.Caller == originalCaller)
			c.check("run records the requesting operator separately", run.RequestedBy == "ops")
			c.check("run preserves the lease id", run.LeaseID == originalLeaseID)
			c.check("run preserves old processing state", run.OldProcessingState == domain.ProcessingConfirmed)
			c.check("run keeps old and new text", strings.Contains(run.OldText, "14") && strings.Contains(run.NewText, "冲突"))
		}
		archives := svc.Archives()
		c.check("old answer is archived", len(archives) == 1)
		if len(archives) == 1 {
			archive := archives[0]
			fmt.Printf("[archive] %s revision=%d removed_bindings=%d\n",
				archive.ID, archive.Revision, len(archive.Dedupe.RemovedBindings))
			c.check("archive retains the lease snapshot", archive.LeaseID == originalLeaseID && archive.LeaseHolder == originalCaller)
			c.check("archive stores the deduplicated old answer", archive.Dedupe.BindingsBefore == archive.Dedupe.BindingsAfter)
		}

		_, err = svc.SelectMemory(answer.ID, regenerated.ID, service.SelectMemoryRequest{
			MemoryID: "MEM-SHIP-48", Actor: "reviewer-4",
		})
		c.check("non-candidate memory cannot be selected", errors.Is(err, service.ErrConflict))
		selected, err := svc.SelectMemory(answer.ID, regenerated.ID, service.SelectMemoryRequest{
			MemoryID: "MEM-REFUND-7", Actor: "reviewer-4", Reason: "手册优先",
		})
		c.check("administrator explicitly selects conflict winner", err == nil)
		c.check("selected memory becomes the new binding", selected != nil &&
			len(selected.Sentence.Bindings) == 1 && selected.Sentence.Bindings[0].MemoryID == "MEM-REFUND-7")
		if _, err := svc.StartReview(answer.ID, "reviewer-4"); err != nil {
			c.check("restart review after regeneration", false)
		}
		final, err := svc.ReviewSentence(answer.ID, regenerated.ID, service.ReviewDecisionRequest{
			Decision: "confirm", Actor: "reviewer-4", Reason: "确认手册口径",
		})
		c.check("regenerated sentence can be confirmed", err == nil && final.Answer.Status == domain.AnswerConfirmed)
	}

	manual, err := svc.DeleteAnswer(answer.ID, "admin", "人工删除旧答案")
	c.check("manual answer deletion archives and releases", err == nil && manual.Released)
	c.check("manual deletion leaves a second archive", len(svc.Archives()) == 2)
	c.check("manual deletion removes the active answer", func() bool { _, ok := svc.Answer(answer.ID); return !ok }())
	c.check("lease is released with the answer", manual.Lease != nil && manual.Lease.Status == domain.LeaseReleased)

	reloaded, err := service.New(clock, store.New(dir))
	c.check("service reloads from JSON", err == nil)
	if err == nil {
		c.check("archives survive reload", len(reloaded.Archives()) == 2)
		c.check("regeneration history survives reload", len(reloaded.Regenerations()) == 1)
		source, ok := reloaded.Source("SRC-PORTAL")
		c.check("deleted source history survives reload", ok && source.Status == domain.SourceDeleted)
		_, ok = reloaded.Answer(answer.ID)
		c.check("manually deleted answer does not return", !ok)
		recall := reloaded.Recall("退款期限是几天？")
		c.check("deleted source is excluded from recall", len(recall.Hits) == 1 && recall.Hits[0].Source.ID == "SRC-HANDBOOK")
	}
	return c.report()
}
