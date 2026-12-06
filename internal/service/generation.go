package service

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"memorytrace/internal/domain"
)

type GenerateRequest struct {
	Question string
	Caller   string
	LeaseTTL time.Duration
}

type GenerateResult struct {
	Answer    *domain.Answer           `json:"answer"`
	Conflicts []domain.Conflict        `json:"conflicts"`
	Excluded  []domain.RecallExclusion `json:"excluded"`
}

func (s *Service) Generate(req GenerateRequest) (*GenerateResult, error) {
	question := strings.TrimSpace(req.Question)
	if question == "" {
		return nil, fmt.Errorf("%w: question is required", ErrInvalidRequest)
	}
	caller := strings.TrimSpace(req.Caller)
	if caller == "" {
		caller = "anonymous"
	}
	ttl := req.LeaseTTL
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowLocked()
	hits, excluded := s.recallLocked(question)
	if len(hits) == 0 {
		return nil, fmt.Errorf("%w: revoked/source-deleted memories are not recalled", ErrNoValidMemory)
	}

	answerID := s.nextIDLocked("ANS")
	answer := &domain.Answer{
		ID:              answerID,
		Question:        question,
		Caller:          caller,
		Status:          domain.AnswerGenerated,
		ProcessingState: domain.ProcessingGenerated,
		Resource:        "answer:" + answerID,
		Revision:        1,
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	lease := s.acquireLeaseLocked(answer.Resource, caller, "answer-generation", now, ttl)
	answer.LeaseID = lease.ID

	for index, hit := range hits {
		sentenceID := s.nextIDLocked("SEN")
		text := strings.TrimSpace(hit.memory.Content)
		reason := strings.TrimSpace(hit.memory.AdoptedReason)
		if reason == "" {
			reason = "memory matched the question"
		}
		if len(hit.keywords) > 0 {
			reason += "；命中关键词：" + strings.Join(hit.keywords, "、")
		}
		sentence := domain.Sentence{
			ID:              sentenceID,
			SegmentIndex:    index,
			Text:            text,
			Status:          domain.SentencePending,
			ProcessingState: domain.ProcessingGenerated,
			Caller:          caller,
			Revision:        1,
			CreatedAt:       now,
			UpdatedAt:       now,
			Bindings: []domain.Binding{{
				ID:              s.nextIDLocked("BND"),
				SentenceID:      sentenceID,
				MemoryID:        hit.memory.ID,
				SourceID:        hit.memory.SourceID,
				Reason:          reason,
				Score:           hit.score,
				MatchedKeywords: append([]string(nil), hit.keywords...),
				ConflictGroup:   hit.memory.ConflictGroup,
				SegmentIndex:    index,
				AffectedSpan: domain.Span{
					Start: 0,
					End:   utf8.RuneCountInString(text),
				},
			}},
		}
		answer.Sentences = append(answer.Sentences, sentence)
	}

	answer.Conflicts = detectConflicts(hits, func(int) string {
		return s.nextIDLocked("CFL")
	})
	if answer.Conflicts == nil {
		answer.Conflicts = []domain.Conflict{}
	}
	for i := range answer.Conflicts {
		answer.Conflicts[i].DetectedAt = now
		answer.Conflicts[i].SentenceIDs = conflictSentenceIDs(answer, answer.Conflicts[i].Group)
	}
	s.state.Answers = append(s.state.Answers, answer)
	s.auditLocked("answer", caller, answer.ID, "generate", "question generated with per-sentence memory bindings", map[string]any{
		"question":   question,
		"lease_id":   lease.ID,
		"memory_ids": memoryIDsFromSentences(answer.Sentences),
		"conflicts":  len(answer.Conflicts),
	})
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	cp := domain.CloneAnswer(*answer)
	conflicts := append([]domain.Conflict{}, cp.Conflicts...)
	excludedCopy := append([]domain.RecallExclusion{}, excluded...)
	return &GenerateResult{
		Answer:    &cp,
		Conflicts: conflicts,
		Excluded:  excludedCopy,
	}, nil
}

func (s *Service) acquireLeaseLocked(resource, holder, scope string, now time.Time, ttl time.Duration) *domain.Lease {
	lease := &domain.Lease{
		ID:        s.nextIDLocked("LSE"),
		Resource:  resource,
		Holder:    holder,
		Scope:     scope,
		Status:    domain.LeaseActive,
		IssuedAt:  now,
		ExpiresAt: now.Add(ttl),
	}
	s.state.Leases = append(s.state.Leases, lease)
	return lease
}

func conflictSentenceIDs(answer *domain.Answer, group string) []string {
	var ids []string
	for _, sentence := range answer.Sentences {
		for _, binding := range sentence.Bindings {
			if binding.ConflictGroup == group {
				ids = append(ids, sentence.ID)
				break
			}
		}
	}
	sort.Strings(ids)
	return ids
}

func memoryIDsFromSentences(sentences []domain.Sentence) []string {
	seen := map[string]bool{}
	var out []string
	for _, sentence := range sentences {
		for _, binding := range sentence.Bindings {
			if binding.MemoryID == "" || seen[binding.MemoryID] {
				continue
			}
			seen[binding.MemoryID] = true
			out = append(out, binding.MemoryID)
		}
	}
	return out
}
