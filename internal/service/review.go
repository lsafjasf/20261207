package service

import (
	"fmt"
	"strings"
	"time"

	"memorytrace/internal/domain"
)

type ReviewDecisionRequest struct {
	Decision string `json:"decision"`
	Actor    string `json:"actor"`
	Reason   string `json:"reason"`
}

type ReviewResult struct {
	Answer   *domain.Answer        `json:"answer"`
	Sentence *domain.Sentence      `json:"sentence"`
	Progress domain.ReviewProgress `json:"progress"`
}

func (s *Service) StartReview(answerID, actor string) (*domain.Answer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.state.Answer(answerID)
	if a == nil {
		return nil, fmt.Errorf("%w: answer %s", ErrNotFound, answerID)
	}
	if a.Status == domain.AnswerInvalidated {
		return nil, fmt.Errorf("%w: answer is invalidated and cannot be reviewed", ErrConflict)
	}
	if a.Status == domain.AnswerReviewing {
		cp := domain.CloneAnswer(*a)
		return &cp, nil
	}
	if countPending(a) == 0 {
		return nil, fmt.Errorf("%w: answer has no pending sentences", ErrConflict)
	}
	now := s.nowLocked()
	a.Status = domain.AnswerReviewing
	a.ProcessingState = domain.ProcessingReviewing
	a.UpdatedAt = now
	actor = defaultActor(actor)
	s.auditLocked("review", actor, a.ID, "start", "step-by-step confirmation started", nil)
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	cp := domain.CloneAnswer(*a)
	return &cp, nil
}

func (s *Service) ReviewSentence(answerID, sentenceID string, req ReviewDecisionRequest) (*ReviewResult, error) {
	decision := strings.ToLower(strings.TrimSpace(req.Decision))
	switch decision {
	case "confirm", "approve", "accept":
		decision = "confirm"
	case "reject", "deny":
		decision = "reject"
	default:
		return nil, fmt.Errorf("%w: decision must be confirm or reject", ErrInvalidRequest)
	}
	actor := defaultActor(req.Actor)

	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.state.Answer(answerID)
	if a == nil {
		return nil, fmt.Errorf("%w: answer %s", ErrNotFound, answerID)
	}
	if a.Status != domain.AnswerReviewing {
		return nil, fmt.Errorf("%w: start review before confirming sentences", ErrConflict)
	}
	sentence, index := findSentence(a, sentenceID)
	if sentence == nil {
		return nil, fmt.Errorf("%w: sentence %s", ErrNotFound, sentenceID)
	}
	if sentence.Status != domain.SentencePending {
		return nil, fmt.Errorf("%w: sentence %s is already %s", ErrConflict, sentenceID, sentence.Status)
	}
	next := nextPendingSentence(a)
	if next == nil || next.ID != sentenceID {
		nextID := ""
		if next != nil {
			nextID = next.ID
		}
		return nil, fmt.Errorf("%w: only the next pending sentence may be reviewed (next=%s)", ErrConflict, nextID)
	}

	now := s.nowLocked()
	before := sentence.Status
	autoRejected := []string{}
	if decision == "confirm" {
		if len(sentence.Bindings) == 0 {
			return nil, fmt.Errorf("%w: sentence %s has no memory binding; select a memory before confirming", ErrConflict, sentenceID)
		}
		sentence.Status = domain.SentenceConfirmed
		sentence.ProcessingState = domain.ProcessingConfirmed
		sentence.ConfirmedAt = &now
		sentence.ConfirmedBy = actor
		sentence.ConfirmNote = strings.TrimSpace(req.Reason)
		if group := sentenceConflictGroup(*sentence); group != "" {
			autoRejected = s.rejectConflictSiblingsLocked(a, sentence.ID, group, actor, now, sentence.ConfirmNote)
			s.resolveConflictLocked(a, group, sentence.ID, firstMemoryID(*sentence))
		}
	} else {
		sentence.Status = domain.SentenceRejected
		sentence.ProcessingState = domain.ProcessingRejected
		sentence.RejectedAt = &now
		sentence.RejectedBy = actor
		sentence.RejectReason = strings.TrimSpace(req.Reason)
	}
	sentence.UpdatedAt = now
	a.Sentences[index] = *sentence

	event := &domain.ReviewEvent{
		ID:                      s.nextIDLocked("REV"),
		AnswerID:                a.ID,
		SentenceID:              sentence.ID,
		Action:                  decision,
		Actor:                   actor,
		Reason:                  strings.TrimSpace(req.Reason),
		BeforeStatus:            before,
		AfterStatus:             sentence.Status,
		AutoRejectedSentenceIDs: autoRejected,
		At:                      now,
	}
	s.state.Reviews = append(s.state.Reviews, event)
	s.recomputeAnswerLocked(a, now)
	s.auditLocked("review", actor, a.ID, decision, event.Reason, map[string]any{
		"sentence_id":   sentence.ID,
		"status":        sentence.Status,
		"auto_rejected": autoRejected,
	})
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	cpAnswer := domain.CloneAnswer(*a)
	cpSentence := domain.CloneSentence(*sentence)
	progress := computeProgress(a)
	return &ReviewResult{
		Answer:   &cpAnswer,
		Sentence: &cpSentence,
		Progress: progress,
	}, nil
}

func (s *Service) ReviewProgress(answerID string) (*domain.ReviewProgress, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.state.Answer(answerID)
	if a == nil {
		return nil, fmt.Errorf("%w: answer %s", ErrNotFound, answerID)
	}
	progress := computeProgress(a)
	return &progress, nil
}

type SelectMemoryRequest struct {
	MemoryID string `json:"memory_id"`
	Actor    string `json:"actor"`
	Reason   string `json:"reason"`
}

// SelectMemory resolves a conflict placeholder created by regeneration. The
// administrator must explicitly choose one already-recorded candidate; the
// service never chooses on their behalf.
func (s *Service) SelectMemory(answerID, sentenceID string, req SelectMemoryRequest) (*ReviewResult, error) {
	actor := defaultActor(req.Actor)
	memoryID := strings.TrimSpace(req.MemoryID)
	if memoryID == "" {
		return nil, fmt.Errorf("%w: memory_id is required", ErrInvalidRequest)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.state.Answer(answerID)
	if a == nil {
		return nil, fmt.Errorf("%w: answer %s", ErrNotFound, answerID)
	}
	sentence, index := findSentence(a, sentenceID)
	if sentence == nil {
		return nil, fmt.Errorf("%w: sentence %s", ErrNotFound, sentenceID)
	}
	if sentence.Status != domain.SentencePending || len(sentence.Bindings) != 0 {
		return nil, fmt.Errorf("%w: sentence %s is not awaiting a memory choice", ErrConflict, sentenceID)
	}
	if next := nextPendingSentence(a); next == nil || next.ID != sentenceID {
		return nil, fmt.Errorf("%w: only the next pending sentence may receive a memory choice", ErrConflict)
	}
	mem := s.state.Memory(memoryID)
	if mem == nil {
		return nil, fmt.Errorf("%w: memory %s", ErrNotFound, memoryID)
	}
	if mem.Status != domain.MemoryActive || mem.SourceID == "" {
		return nil, fmt.Errorf("%w: memory %s is not active", ErrConflict, memoryID)
	}
	src := s.state.Source(mem.SourceID)
	if src == nil || src.Status != domain.SourceActive {
		return nil, fmt.Errorf("%w: memory %s has no active source", ErrConflict, memoryID)
	}
	if !recordedCandidate(s.state, a.ID, sentenceID, memoryID) {
		return nil, fmt.Errorf("%w: memory %s was not recorded as a regeneration candidate", ErrConflict, memoryID)
	}
	now := s.nowLocked()
	text := strings.TrimSpace(mem.Content)
	reason := firstNonEmpty(req.Reason, "manual choice after regeneration conflict")
	binding := domain.Binding{
		ID:              s.nextIDLocked("BND"),
		SentenceID:      sentence.ID,
		MemoryID:        mem.ID,
		SourceID:        mem.SourceID,
		Reason:          "人工在冲突候选中选定记忆 " + mem.ID + "：" + reason,
		Score:           100,
		MatchedKeywords: append([]string(nil), mem.Keywords...),
		ConflictGroup:   mem.ConflictGroup,
		SegmentIndex:    sentence.SegmentIndex,
		AffectedSpan:    domain.Span{Start: 0, End: len([]rune(text))},
	}
	sentence.PreviousText = sentence.Text
	sentence.Text = text
	sentence.Bindings = []domain.Binding{binding}
	sentence.Status = domain.SentencePending
	sentence.ProcessingState = domain.ProcessingNeedsReview
	sentence.InvalidReason = ""
	sentence.UpdatedAt = now
	a.Sentences[index] = *sentence
	a.Status = domain.AnswerNeedsReview
	a.ProcessingState = domain.ProcessingNeedsReview
	a.UpdatedAt = now
	for _, run := range s.state.Regenerations {
		if run.AnswerID == a.ID && run.SentenceID == sentenceID {
			run.ReplacementMemoryID = mem.ID
			run.NewText = text
			run.NewProcessingState = sentence.ProcessingState
			run.Status = "resolved_manually"
		}
	}
	s.auditLocked("review", actor, a.ID, "select_memory", reason, map[string]any{
		"sentence_id": sentence.ID,
		"memory_id":   mem.ID,
	})
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	cpAnswer := domain.CloneAnswer(*a)
	cpSentence := domain.CloneSentence(*sentence)
	progress := computeProgress(a)
	return &ReviewResult{Answer: &cpAnswer, Sentence: &cpSentence, Progress: progress}, nil
}

func recordedCandidate(st *domain.State, answerID, sentenceID, memoryID string) bool {
	for _, run := range st.Regenerations {
		if run.AnswerID != answerID || run.SentenceID != sentenceID {
			continue
		}
		for _, id := range run.MemoryIDs {
			if id == memoryID {
				return true
			}
		}
	}
	return false
}

func (s *Service) rejectConflictSiblingsLocked(a *domain.Answer, chosenID, group, actor string, now time.Time, note string) []string {
	var rejected []string
	reason := "conflict resolved in favour of " + chosenID
	if note != "" {
		reason += ": " + note
	}
	for i := range a.Sentences {
		sib := &a.Sentences[i]
		if sib.ID == chosenID || sib.Status != domain.SentencePending {
			continue
		}
		if sentenceConflictGroup(*sib) != group {
			continue
		}
		sib.Status = domain.SentenceRejected
		sib.ProcessingState = domain.ProcessingRejected
		sib.RejectedAt = &now
		sib.RejectedBy = "system:conflict"
		sib.RejectReason = reason
		sib.UpdatedAt = now
		rejected = append(rejected, sib.ID)
		s.state.Reviews = append(s.state.Reviews, &domain.ReviewEvent{
			ID:           s.nextIDLocked("REV"),
			AnswerID:     a.ID,
			SentenceID:   sib.ID,
			Action:       "auto_reject_conflict",
			Actor:        actor,
			Reason:       reason,
			BeforeStatus: domain.SentencePending,
			AfterStatus:  domain.SentenceRejected,
			At:           now,
		})
	}
	return rejected
}

func (s *Service) resolveConflictLocked(a *domain.Answer, group, sentenceID, memoryID string) {
	for i := range a.Conflicts {
		if a.Conflicts[i].Group == group {
			a.Conflicts[i].ResolvedSentenceID = sentenceID
			a.Conflicts[i].ResolvedMemoryID = memoryID
		}
	}
}

func (s *Service) recomputeAnswerLocked(a *domain.Answer, now time.Time) {
	progress := computeProgress(a)
	switch {
	case progress.Pending > 0:
		a.Status = domain.AnswerReviewing
		a.ProcessingState = domain.ProcessingReviewing
	case progress.Invalid > 0:
		a.Status = domain.AnswerInvalidated
		a.ProcessingState = domain.ProcessingInvalidated
	case progress.Confirmed > 0:
		a.Status = domain.AnswerConfirmed
		a.ProcessingState = domain.ProcessingConfirmed
	default:
		a.Status = domain.AnswerNeedsReview
		a.ProcessingState = domain.ProcessingNeedsReview
	}
	a.UpdatedAt = now
}

func computeProgress(a *domain.Answer) domain.ReviewProgress {
	out := domain.ReviewProgress{
		AnswerID:        a.ID,
		Status:          a.Status,
		ProcessingState: a.ProcessingState,
		Total:           len(a.Sentences),
	}
	for _, sentence := range a.Sentences {
		switch sentence.Status {
		case domain.SentenceConfirmed:
			out.Confirmed++
		case domain.SentenceRejected:
			out.Rejected++
		case domain.SentenceInvalid:
			out.Invalid++
		case domain.SentencePending:
			out.Pending++
		}
	}
	out.Complete = out.Pending == 0
	if next := nextPendingSentence(a); next != nil {
		out.NextSentenceID = next.ID
		out.NextSegmentIndex = next.SegmentIndex
	}
	return out
}

func nextPendingSentence(a *domain.Answer) *domain.Sentence {
	for i := range a.Sentences {
		if a.Sentences[i].Status == domain.SentencePending {
			return &a.Sentences[i]
		}
	}
	return nil
}

func findSentence(a *domain.Answer, sentenceID string) (*domain.Sentence, int) {
	for i := range a.Sentences {
		if a.Sentences[i].ID == sentenceID {
			return &a.Sentences[i], i
		}
	}
	return nil, -1
}

func sentenceConflictGroup(sentence domain.Sentence) string {
	for _, binding := range sentence.Bindings {
		if binding.ConflictGroup != "" {
			return binding.ConflictGroup
		}
	}
	return ""
}

func firstMemoryID(sentence domain.Sentence) string {
	if len(sentence.Bindings) == 0 {
		return ""
	}
	return sentence.Bindings[0].MemoryID
}

func countPending(a *domain.Answer) int {
	n := 0
	for _, sentence := range a.Sentences {
		if sentence.Status == domain.SentencePending {
			n++
		}
	}
	return n
}

func defaultActor(actor string) string {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return "reviewer"
	}
	return actor
}
