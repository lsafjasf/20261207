package service

import (
	"fmt"
	"strings"

	"memorytrace/internal/domain"
)

// TraceSentence returns the per-sentence audit trail: every influencing memory,
// its source, the exact segment span, review events, and regeneration history.
func (s *Service) TraceSentence(answerID, sentenceID string) (*domain.SentenceTrace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.state.Answer(answerID)
	if a == nil {
		return nil, fmt.Errorf("%w: answer %s", ErrNotFound, answerID)
	}
	sentence, _ := findSentence(a, sentenceID)
	if sentence == nil {
		return nil, fmt.Errorf("%w: sentence %s", ErrNotFound, sentenceID)
	}
	return s.buildTraceLocked(a, sentence), nil
}

// TraceSentenceByID is convenient for callers that only retain a sentence ID.
func (s *Service) TraceSentenceByID(sentenceID string) (*domain.SentenceTrace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.state.Answers {
		for i := range a.Sentences {
			if a.Sentences[i].ID == sentenceID {
				return s.buildTraceLocked(a, &a.Sentences[i]), nil
			}
		}
	}
	return nil, fmt.Errorf("%w: sentence %s", ErrNotFound, sentenceID)
}

func (s *Service) buildTraceLocked(a *domain.Answer, sentence *domain.Sentence) *domain.SentenceTrace {
	trace := &domain.SentenceTrace{
		AnswerID:      a.ID,
		Question:      a.Question,
		AnswerStatus:  a.Status,
		Sentence:      domain.CloneSentence(*sentence),
		Bindings:      make([]domain.BindingView, 0, len(sentence.Bindings)),
		Influences:    make([]domain.Influence, 0, len(sentence.Bindings)),
		ReviewEvents:  []*domain.ReviewEvent{},
		Regenerations: []*domain.RegenerationRun{},
		Lease:         cloneLease(s.state.Lease(a.LeaseID)),
		Valid:         sentence.Status != domain.SentenceInvalid,
	}
	for _, binding := range sentence.Bindings {
		mem := s.state.Memory(binding.MemoryID)
		src := s.state.Source(binding.SourceID)
		trace.Bindings = append(trace.Bindings, domain.BindingView{
			Binding: binding,
			Memory:  cloneMemory(mem),
			Source:  cloneSource(src),
		})
		influence := domain.Influence{
			SegmentIndex: binding.SegmentIndex,
			SentenceID:   sentence.ID,
			Text:         sentence.Text,
			MemoryID:     binding.MemoryID,
			SourceID:     binding.SourceID,
			Reason:       binding.Reason,
			Score:        binding.Score,
			Span:         binding.AffectedSpan,
			Available:    mem != nil && src != nil && mem.Status == domain.MemoryActive && src.Status == domain.SourceActive,
		}
		if mem != nil {
			influence.MemoryStatus = mem.Status
		}
		if src != nil {
			influence.SourceStatus = src.Status
		}
		trace.Influences = append(trace.Influences, influence)
		if !influence.Available && trace.Valid {
			trace.Valid = false
			switch {
			case mem == nil:
				trace.InvalidReason = "memory " + binding.MemoryID + " is missing"
			case mem.Status == domain.MemoryRevoked:
				trace.InvalidReason = "memory " + mem.ID + " was revoked"
			case src == nil:
				trace.InvalidReason = "source " + binding.SourceID + " is missing"
			case src.Status == domain.SourceDeleted:
				trace.InvalidReason = "source " + src.ID + " was deleted"
			}
		}
	}
	if len(sentence.Bindings) == 0 && sentence.Status != domain.SentenceRejected {
		trace.Valid = false
		if trace.InvalidReason == "" {
			trace.InvalidReason = "sentence has no active memory binding"
		}
	}
	for _, event := range s.state.Reviews {
		if event.AnswerID == a.ID && event.SentenceID == sentence.ID {
			trace.ReviewEvents = append(trace.ReviewEvents, cloneReview(event))
		}
	}
	for _, run := range s.state.Regenerations {
		if run.AnswerID == a.ID && run.SentenceID == sentence.ID {
			trace.Regenerations = append(trace.Regenerations, cloneRun(run))
		}
	}
	if sentence.Status == domain.SentenceInvalid && trace.InvalidReason == "" {
		trace.InvalidReason = sentence.InvalidReason
	}
	if !trace.Valid && trace.InvalidReason == "" {
		trace.InvalidReason = sentence.InvalidReason
	}
	if sentence.Status == domain.SentenceInvalid && !strings.Contains(trace.InvalidReason, "invalid") {
		// Keep the sentence's own reason authoritative when it is available.
		if sentence.InvalidReason != "" {
			trace.InvalidReason = sentence.InvalidReason
		}
	}
	return trace
}
