package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"memorytrace/internal/domain"
	"memorytrace/internal/service"
)

func runGenerationScenario(root string) bool {
	c := &checker{name: "generation-trace-review"}
	svc, _, dir, err := newScenario(root, "generation")
	if err != nil {
		c.check("create scenario service", false)
		_ = c.report()
		return false
	}
	c.check("scenario state is a JSON file", strings.HasSuffix(svc.StatePath(), "state.json"))
	fmt.Printf("[state] %s\n", dir)

	generated, err := svc.Generate(service.GenerateRequest{
		Question: "退款期限是几天？", Caller: "alice", LeaseTTL: 2 * time.Hour,
	})
	c.check("generate refund answer", err == nil && generated != nil)
	if generated == nil {
		_ = c.report()
		return false
	}
	answer := generated.Answer
	fmt.Printf("[answer] %s question=%s caller=%s lease=%s\n", answer.ID, answer.Question, answer.Caller, answer.LeaseID)
	c.check("two conflicting candidates are both present", len(answer.Sentences) == 2)
	c.check("conflict group is recorded", len(answer.Conflicts) == 1 && answer.Conflicts[0].Group == "refund-window")

	memorySeen := map[string]bool{}
	for _, sentence := range answer.Sentences {
		c.check("sentence has exactly one memory binding", len(sentence.Bindings) == 1)
		if len(sentence.Bindings) == 0 {
			continue
		}
		binding := sentence.Bindings[0]
		memorySeen[binding.MemoryID] = true
		fmt.Printf("[sentence] %s segment=%d span=%d..%d memory=%s reason=%s\n",
			sentence.ID, sentence.SegmentIndex, binding.AffectedSpan.Start, binding.AffectedSpan.End,
			binding.MemoryID, binding.Reason)
		c.check("binding identifies the generated segment", binding.SentenceID == sentence.ID && binding.SegmentIndex == sentence.SegmentIndex)
		c.check("adoption reason is retained", strings.TrimSpace(binding.Reason) != "")
		trace, traceErr := svc.TraceSentence(answer.ID, sentence.ID)
		c.check("per-sentence traceback succeeds", traceErr == nil)
		if traceErr == nil {
			c.check("trace names memory and source", len(trace.Influences) == 1 &&
				trace.Influences[0].MemoryID == binding.MemoryID &&
				trace.Influences[0].SourceID == binding.SourceID)
			c.check("trace points to the affected span", trace.Influences[0].Span == binding.AffectedSpan)
		}
	}
	c.check("both conflicting memories stay explicit", memorySeen["MEM-REFUND-7"] && memorySeen["MEM-REFUND-14"])

	recall := svc.Recall("退款期限是几天？")
	c.check("recall returns both hits", len(recall.Hits) == 2)
	c.check("recall exposes the conflict", len(recall.Conflicts) == 1)

	started, err := svc.StartReview(answer.ID, "reviewer-1")
	c.check("step-by-step review starts", err == nil && started.Status == domain.AnswerReviewing)
	progress, err := svc.ReviewProgress(answer.ID)
	c.check("first pending sentence is the review cursor", err == nil && progress.NextSentenceID == answer.Sentences[0].ID)
	_, err = svc.ReviewSentence(answer.ID, answer.Sentences[1].ID, service.ReviewDecisionRequest{
		Decision: "confirm", Actor: "reviewer-1",
	})
	c.check("cannot confirm out of order", errors.Is(err, service.ErrConflict))

	reviewed, err := svc.ReviewSentence(answer.ID, answer.Sentences[0].ID, service.ReviewDecisionRequest{
		Decision: "confirm", Actor: "reviewer-1", Reason: "采用门户公告",
	})
	c.check("confirm current sentence", err == nil)
	if reviewed != nil {
		c.check("answer completes after the stepwise review", reviewed.Answer.Status == domain.AnswerConfirmed)
		c.check("conflicting sibling is explicitly rejected", reviewed.Progress.Rejected == 1)
		rejected := reviewed.Answer.Sentences[1]
		c.check("rejection names the chosen sentence", strings.Contains(rejected.RejectReason, answer.Sentences[0].ID))
		rejectedTrace, traceErr := svc.TraceSentenceByID(rejected.ID)
		c.check("auto rejection is in the audit trail", traceErr == nil && len(rejectedTrace.ReviewEvents) > 0 &&
			rejectedTrace.ReviewEvents[0].Action == "auto_reject_conflict")
	}
	return c.report()
}
