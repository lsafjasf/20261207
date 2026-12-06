package main

import (
	"errors"
	"fmt"
	"strings"

	"memorytrace/internal/domain"
	"memorytrace/internal/service"
)

func runRevocationScenario(root string) bool {
	c := &checker{name: "revocation-invalidation"}
	svc, _, dir, err := newScenario(root, "revocation")
	if err != nil {
		c.check("create scenario service", false)
		_ = c.report()
		return false
	}
	fmt.Printf("[state] %s\n", dir)
	generated, err := svc.Generate(service.GenerateRequest{Question: "退款期限是几天？", Caller: "alice"})
	c.check("generate refund answer", err == nil && generated != nil)
	if generated == nil {
		_ = c.report()
		return false
	}
	answer := generated.Answer
	if _, err := svc.StartReview(answer.ID, "reviewer-2"); err != nil {
		c.check("start review", false)
		_ = c.report()
		return false
	}
	reviewed, err := svc.ReviewSentence(answer.ID, answer.Sentences[0].ID, service.ReviewDecisionRequest{
		Decision: "confirm", Actor: "reviewer-2",
	})
	c.check("confirm a conclusion bound to a memory", err == nil)
	if reviewed == nil {
		_ = c.report()
		return false
	}
	chosen := reviewed.Sentence
	memoryID := chosen.Bindings[0].MemoryID
	fmt.Printf("[revoke] %s (used by %s, segment %d)\n", memoryID, chosen.ID, chosen.SegmentIndex)
	revoked, err := svc.RevokeMemory(memoryID, "admin", "用户撤回这条记忆")
	c.check("revocation succeeds", err == nil)
	c.check("bound conclusion is counted as invalidated", revoked != nil && revoked.Invalidated == 1)

	updated, ok := svc.Answer(answer.ID)
	c.check("answer is marked invalid", ok && updated.Status == domain.AnswerInvalidated)
	trace, err := svc.TraceSentenceByID(chosen.ID)
	c.check("sentence traceback is invalid", err == nil && !trace.Valid)
	c.check("trace explains the revocation", err == nil && strings.Contains(trace.InvalidReason, "revoked"))
	c.check("historical binding stays attached", err == nil && len(trace.Bindings) == 1)
	c.check("memory status is visible as revoked", err == nil && trace.Bindings[0].Memory.Status == domain.MemoryRevoked)

	recall := svc.Recall("退款期限是几天？")
	c.check("revoked memory is not recalled", len(recall.Hits) == 1 && recall.Hits[0].Memory.ID != memoryID)
	excluded := false
	for _, item := range recall.Excluded {
		if item.MemoryID == memoryID && item.Reason == "memory_revoked" {
			excluded = true
		}
	}
	c.check("revoked memory is reported as an exclusion", excluded)

	replacement, err := svc.Generate(service.GenerateRequest{Question: "退款期限是几天？", Caller: "alice"})
	c.check("new answer generation still works from remaining memory", err == nil && replacement != nil)
	if replacement != nil {
		c.check("new answer has only the remaining memory", len(replacement.Answer.Sentences) == 1)
		c.check("new answer never points at the revoked memory", replacement.Answer.Sentences[0].Bindings[0].MemoryID != memoryID)
		remaining := replacement.Answer.Sentences[0].Bindings[0].MemoryID
		if _, err := svc.RevokeMemory(remaining, "admin", "剩余记忆也撤回"); err != nil {
			c.check("revoke remaining memory", false)
		}
	}
	_, err = svc.Generate(service.GenerateRequest{Question: "退款期限是几天？", Caller: "alice"})
	c.check("generation fails instead of silently recalling", errors.Is(err, service.ErrNoValidMemory))
	recall = svc.Recall("退款期限是几天？")
	c.check("explicit recall returns no revoked hits", len(recall.Hits) == 0)
	return c.report()
}
