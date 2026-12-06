package service

import (
	"fmt"
	"strings"

	"memorytrace/internal/domain"
)

type RevokeResult struct {
	Memory              *domain.Memory `json:"memory"`
	AffectedAnswerIDs   []string       `json:"affected_answer_ids"`
	AffectedSentenceIDs []string       `json:"affected_sentence_ids"`
	Invalidated         int            `json:"invalidated"`
}

// RevokeMemory invalidates every conclusion that used the memory. It never
// substitutes a similar memory and never removes the historical binding.
func (s *Service) RevokeMemory(memoryID, actor, reason string) (*RevokeResult, error) {
	actor = defaultActor(actor)
	s.mu.Lock()
	defer s.mu.Unlock()
	mem := s.state.Memory(memoryID)
	if mem == nil {
		return nil, fmt.Errorf("%w: memory %s", ErrNotFound, memoryID)
	}
	if mem.Status == domain.MemoryRevoked {
		return nil, fmt.Errorf("%w: memory %s already revoked", ErrConflict, memoryID)
	}
	now := s.nowLocked()
	mem.Status = domain.MemoryRevoked
	mem.RevokedAt = &now
	mem.RevokedBy = actor
	mem.RevokeReason = strings.TrimSpace(reason)
	if mem.RevokeReason == "" {
		mem.RevokeReason = "manual revocation"
	}

	result := &RevokeResult{
		Memory:              cloneMemory(mem),
		AffectedAnswerIDs:   []string{},
		AffectedSentenceIDs: []string{},
	}
	answerSeen := map[string]bool{}
	for _, a := range s.state.Answers {
		changed := false
		for i := range a.Sentences {
			sentence := &a.Sentences[i]
			if sentence.Status == domain.SentenceRejected || sentence.Status == domain.SentenceInvalid {
				continue
			}
			if !sentenceUsesMemory(*sentence, memoryID) {
				continue
			}
			sentence.Status = domain.SentenceInvalid
			sentence.ProcessingState = domain.ProcessingInvalidated
			sentence.InvalidReason = fmt.Sprintf("memory %s revoked by %s: %s", memoryID, actor, mem.RevokeReason)
			sentence.UpdatedAt = now
			result.AffectedSentenceIDs = append(result.AffectedSentenceIDs, sentence.ID)
			result.Invalidated++
			changed = true
		}
		if changed {
			a.Status = domain.AnswerInvalidated
			a.ProcessingState = domain.ProcessingInvalidated
			a.InvalidReason = fmt.Sprintf("a bound memory was revoked: %s", memoryID)
			a.UpdatedAt = now
			if !answerSeen[a.ID] {
				answerSeen[a.ID] = true
				result.AffectedAnswerIDs = append(result.AffectedAnswerIDs, a.ID)
			}
		}
	}
	s.auditLocked("memory", actor, mem.ID, "revoke", mem.RevokeReason, map[string]any{
		"affected_answers":   result.AffectedAnswerIDs,
		"affected_sentences": result.AffectedSentenceIDs,
		"silent_substitute":  false,
	})
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return result, nil
}

type DeleteAnswerResult struct {
	Archive  *domain.Archive `json:"archive"`
	Lease    *domain.Lease   `json:"lease,omitempty"`
	Deleted  string          `json:"deleted_answer_id"`
	Released bool            `json:"lease_released"`
}

func (s *Service) DeleteAnswer(answerID, actor, reason string) (*DeleteAnswerResult, error) {
	actor = defaultActor(actor)
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "manual answer deletion"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.state.Answer(answerID)
	if a == nil {
		return nil, fmt.Errorf("%w: answer %s", ErrNotFound, answerID)
	}
	now := s.nowLocked()
	archive := s.archiveAnswerLocked(a, reason, actor)
	lease := s.state.Lease(a.LeaseID)
	released := false
	if lease != nil && lease.Status != domain.LeaseReleased {
		s.releaseLeaseLocked(lease, actor, reason, now)
		released = true
	}
	for i := range s.state.Answers {
		if s.state.Answers[i].ID == answerID {
			s.state.Answers = append(s.state.Answers[:i], s.state.Answers[i+1:]...)
			break
		}
	}
	s.auditLocked("answer", actor, answerID, "delete", reason, map[string]any{
		"archive_id":     archive.ID,
		"lease_id":       archive.LeaseID,
		"lease_released": released,
		"dedupe":         archive.Dedupe,
	})
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return &DeleteAnswerResult{
		Archive:  cloneArchive(archive),
		Lease:    cloneLease(lease),
		Deleted:  answerID,
		Released: released,
	}, nil
}

type AddMemoryRequest struct {
	SourceID      string   `json:"source_id"`
	Topic         string   `json:"topic"`
	Content       string   `json:"content"`
	Keywords      []string `json:"keywords"`
	ConflictGroup string   `json:"conflict_group"`
	AdoptedReason string   `json:"adopted_reason"`
	Version       int      `json:"version"`
}

func (s *Service) AddMemory(actor string, req AddMemoryRequest) (*domain.Memory, error) {
	actor = defaultActor(actor)
	req.SourceID = strings.TrimSpace(req.SourceID)
	req.Topic = strings.TrimSpace(req.Topic)
	req.Content = strings.TrimSpace(req.Content)
	if req.SourceID == "" || req.Topic == "" || req.Content == "" {
		return nil, fmt.Errorf("%w: source_id, topic and content are required", ErrInvalidRequest)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	src := s.state.Source(req.SourceID)
	if src == nil {
		return nil, fmt.Errorf("%w: source %s", ErrNotFound, req.SourceID)
	}
	if src.Status == domain.SourceDeleted {
		return nil, fmt.Errorf("%w: source %s was deleted", ErrConflict, req.SourceID)
	}
	keywords := cleanStrings(req.Keywords)
	if len(keywords) == 0 {
		return nil, fmt.Errorf("%w: at least one keyword is required", ErrInvalidRequest)
	}
	version := req.Version
	if version <= 0 {
		version = 1
	}
	now := s.nowLocked()
	mem := &domain.Memory{
		ID:            s.nextIDLocked("MEM"),
		SourceID:      req.SourceID,
		Topic:         req.Topic,
		Content:       req.Content,
		Keywords:      keywords,
		ConflictGroup: strings.TrimSpace(req.ConflictGroup),
		AdoptedReason: firstNonEmpty(req.AdoptedReason, "manually added memory"),
		Status:        domain.MemoryActive,
		Version:       version,
		CreatedAt:     now,
	}
	s.state.Memories = append(s.state.Memories, mem)
	s.auditLocked("memory", actor, mem.ID, "add", mem.AdoptedReason, map[string]any{
		"source_id": mem.SourceID,
		"topic":     mem.Topic,
	})
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneMemory(mem), nil
}

func sentenceUsesMemory(sentence domain.Sentence, memoryID string) bool {
	for _, binding := range sentence.Bindings {
		if binding.MemoryID == memoryID {
			return true
		}
	}
	return false
}

func cleanStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
