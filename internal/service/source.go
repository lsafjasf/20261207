package service

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"memorytrace/internal/domain"
)

type SourceDeleteRequest struct {
	Actor  string `json:"actor"`
	Reason string `json:"reason"`
	Caller string `json:"caller"`
}

type LeasePreservation struct {
	AnswerID  string    `json:"answer_id"`
	LeaseID   string    `json:"lease_id"`
	Holder    string    `json:"holder"`
	Status    string    `json:"status"`
	ExpiresAt time.Time `json:"expires_at"`
}

type SourceDeleteResult struct {
	Source              *domain.Source      `json:"source"`
	ArchiveIDs          []string            `json:"archive_ids"`
	RunIDs              []string            `json:"run_ids"`
	AffectedAnswerIDs   []string            `json:"affected_answer_ids"`
	AffectedSentenceIDs []string            `json:"affected_sentence_ids"`
	Regenerated         int                 `json:"regenerated"`
	NoReplacement       int                 `json:"no_replacement"`
	ConflictPending     int                 `json:"conflict_pending"`
	Leases              []LeasePreservation `json:"leases"`
}

func (s *Service) DeleteSource(sourceID string, req SourceDeleteRequest) (*SourceDeleteResult, error) {
	actor := defaultActor(req.Actor)
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = "manual source deletion"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	src := s.state.Source(sourceID)
	if src == nil {
		return nil, fmt.Errorf("%w: source %s", ErrNotFound, sourceID)
	}
	if src.Status == domain.SourceDeleted {
		return nil, fmt.Errorf("%w: source %s already deleted", ErrConflict, sourceID)
	}
	now := s.nowLocked()
	src.Status = domain.SourceDeleted
	src.DeletedAt = &now
	src.DeletedBy = actor
	src.DeleteReason = reason

	result := &SourceDeleteResult{
		Source:              cloneSource(src),
		ArchiveIDs:          []string{},
		RunIDs:              []string{},
		AffectedAnswerIDs:   []string{},
		AffectedSentenceIDs: []string{},
		Leases:              []LeasePreservation{},
	}
	for ai := range s.state.Answers {
		a := s.state.Answers[ai]
		if !answerNeedsSourceRegeneration(a, sourceID) {
			continue
		}
		archive := s.archiveAnswerLocked(a, "source_deleted:"+sourceID, firstNonEmpty(req.Caller, actor))
		result.ArchiveIDs = append(result.ArchiveIDs, archive.ID)
		result.AffectedAnswerIDs = append(result.AffectedAnswerIDs, a.ID)
		lease := s.ensureAnswerLeaseLocked(a, now)
		result.Leases = append(result.Leases, LeasePreservation{
			AnswerID:  a.ID,
			LeaseID:   lease.ID,
			Holder:    lease.Holder,
			Status:    leaseStatusAt(lease, now),
			ExpiresAt: lease.ExpiresAt,
		})

		changed := false
		for i := range a.Sentences {
			sentence := &a.Sentences[i]
			if sentence.Status == domain.SentenceRejected || sentence.Status == domain.SentenceInvalid {
				continue
			}
			if !sentenceUsesSource(sentence.Bindings, sourceID) {
				continue
			}
			run := s.regenerateSentenceLocked(a, sentence, sourceID, reason, actor, req.Caller, now)
			result.RunIDs = append(result.RunIDs, run.ID)
			result.AffectedSentenceIDs = append(result.AffectedSentenceIDs, sentence.ID)
			switch run.Status {
			case "completed":
				result.Regenerated++
			case "conflict_pending":
				result.ConflictPending++
			default:
				result.NoReplacement++
			}
			changed = true
		}
		if !changed {
			continue
		}
		a.Revision++
		a.UpdatedAt = now
		if anyInvalidSentence(a) && !anyPendingSentence(a) {
			a.Status = domain.AnswerInvalidated
			a.ProcessingState = domain.ProcessingInvalidated
			a.InvalidReason = "all affected sentences lost their source and no replacement was available"
		} else {
			a.Status = domain.AnswerNeedsReview
			a.ProcessingState = domain.ProcessingNeedsReview
			a.InvalidReason = "source " + sourceID + " was deleted; affected sentences require re-confirmation"
		}
	}
	s.auditLocked("source", actor, sourceID, "delete", reason, map[string]any{
		"archive_ids":           result.ArchiveIDs,
		"run_ids":               result.RunIDs,
		"affected_answer_ids":   result.AffectedAnswerIDs,
		"affected_sentence_ids": result.AffectedSentenceIDs,
		"caller":                req.Caller,
	})
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return result, nil
}

type replacementCandidate struct {
	memory   *domain.Memory
	score    int
	keywords []string
}

func (s *Service) regenerateSentenceLocked(
	a *domain.Answer,
	sentence *domain.Sentence,
	deletedSourceID, reason, actor, requestCaller string,
	now time.Time,
) *domain.RegenerationRun {
	lease := s.ensureAnswerLeaseLocked(a, now)
	oldText := sentence.Text
	oldState := sentence.ProcessingState
	oldMemoryIDs := memoryIDsFromSentences([]domain.Sentence{*sentence})
	topics := topicsForBindings(s.state, sentence.Bindings)
	topicNames := topicNames(topics)

	candidates, conflict := s.replacementCandidatesLocked(a, sentence, deletedSourceID, topics)
	run := &domain.RegenerationRun{
		ID:                 s.nextIDLocked("REG"),
		AnswerID:           a.ID,
		SentenceID:         sentence.ID,
		SourceID:           deletedSourceID,
		Reason:             reason,
		OldText:            oldText,
		OldProcessingState: oldState,
		Caller:             firstNonEmpty(sentence.Caller, a.Caller, requestCaller),
		RequestedBy:        actor,
		LeaseID:            lease.ID,
		LeaseHolder:        lease.Holder,
		LeaseStatus:        leaseStatusAt(lease, now),
		LeaseExpiresAt:     lease.ExpiresAt,
		MemoryIDs:          append([]string(nil), oldMemoryIDs...),
		At:                 now,
	}
	if conflict {
		ids := candidateMemoryIDs(candidates)
		run.MemoryIDs = append(run.MemoryIDs, ids...)
		run.ConflictDetected = true
		run.Status = "conflict_pending"
		sentence.PreviousText = oldText
		sentence.Text = fmt.Sprintf(
			"来源 %s 已删除；%s 仍存在相似但冲突的记忆（%s），本句需人工确认后再采用。",
			deletedSourceID, joinNonEmpty(topicNames), strings.Join(ids, "、"),
		)
		sentence.Status = domain.SentencePending
		sentence.ProcessingState = domain.ProcessingNeedsReview
		sentence.Bindings = nil
		sentence.InvalidReason = "conflicting replacement requires manual choice"
	} else if len(candidates) > 0 {
		bindings := make([]domain.Binding, 0, len(candidates))
		var contents []string
		for _, candidate := range candidates {
			sentenceID := sentence.ID
			binding := domain.Binding{
				ID:              s.nextIDLocked("BND"),
				SentenceID:      sentenceID,
				MemoryID:        candidate.memory.ID,
				SourceID:        candidate.memory.SourceID,
				Score:           candidate.score,
				MatchedKeywords: append([]string(nil), candidate.keywords...),
				ConflictGroup:   candidate.memory.ConflictGroup,
				SegmentIndex:    sentence.SegmentIndex,
				AffectedSpan:    domain.Span{Start: 0, End: len([]rune(candidate.memory.Content))},
			}
			binding.Reason = fmt.Sprintf(
				"来源 %s 已删除，按原主题 %s 重新生成；采用记忆 %s（%s）",
				deletedSourceID, candidate.memory.Topic, candidate.memory.ID,
				firstNonEmpty(candidate.memory.AdoptedReason, "active replacement memory"),
			)
			bindings = append(bindings, binding)
			contents = append(contents, strings.TrimSpace(candidate.memory.Content))
			run.MemoryIDs = append(run.MemoryIDs, candidate.memory.ID)
		}
		sentence.PreviousText = oldText
		sentence.Text = strings.Join(contents, "；")
		sentence.Status = domain.SentencePending
		sentence.ProcessingState = domain.ProcessingNeedsReview
		sentence.Bindings = bindings
		sentence.InvalidReason = ""
		run.ReplacementMemoryID = candidates[0].memory.ID
		run.Status = "completed"
	} else {
		run.Status = "no_replacement"
		sentence.PreviousText = oldText
		sentence.Text = fmt.Sprintf(
			"来源 %s 已删除，关于 %s 暂无可用的替代记忆，本句已失效。",
			deletedSourceID, joinNonEmpty(topicNames),
		)
		sentence.Status = domain.SentenceInvalid
		sentence.ProcessingState = domain.ProcessingRegenerationFail
		sentence.Bindings = nil
		sentence.InvalidReason = "source deleted and no active replacement memory exists"
	}
	sentence.Revision++
	sentence.UpdatedAt = now
	sentence.Regenerations = append(sentence.Regenerations, run.ID)
	run.NewText = sentence.Text
	run.NewProcessingState = sentence.ProcessingState
	run.ConflictDetected = run.ConflictDetected || conflict
	s.state.Regenerations = append(s.state.Regenerations, run)
	return run
}

func (s *Service) replacementCandidatesLocked(
	a *domain.Answer,
	sentence *domain.Sentence,
	deletedSourceID string,
	topics map[string]bool,
) ([]replacementCandidate, bool) {
	var candidates []replacementCandidate
	for _, mem := range s.state.Memories {
		if mem.Status != domain.MemoryActive || mem.SourceID == deletedSourceID {
			continue
		}
		src := s.state.Source(mem.SourceID)
		if src == nil || src.Status != domain.SourceActive {
			continue
		}
		score := 0
		keywords := []string{}
		if topics[mem.Topic] {
			score += 100
		}
		if matchScore, matched := matchQuestion(a.Question+" "+sentence.Text, mem); matchScore > 0 {
			score += matchScore
			keywords = matched
		}
		if score <= 0 {
			continue
		}
		candidates = append(candidates, replacementCandidate{memory: mem, score: score, keywords: keywords})
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		return candidates[i].memory.ID < candidates[j].memory.ID
	})
	if len(candidates) == 0 {
		return nil, false
	}
	oldGroups := map[string]bool{}
	for _, binding := range sentence.Bindings {
		if binding.ConflictGroup != "" {
			oldGroups[binding.ConflictGroup] = true
		}
	}
	conflict := false
	for _, candidate := range candidates {
		if candidate.memory.ConflictGroup != "" && oldGroups[candidate.memory.ConflictGroup] {
			conflict = true
		}
	}
	groupContent := map[string]map[string]bool{}
	for _, candidate := range candidates {
		group := candidate.memory.ConflictGroup
		if group == "" {
			continue
		}
		if groupContent[group] == nil {
			groupContent[group] = map[string]bool{}
		}
		groupContent[group][strings.TrimSpace(candidate.memory.Content)] = true
		if len(groupContent[group]) > 1 {
			conflict = true
		}
	}
	return candidates, conflict
}

func candidateMemoryIDs(candidates []replacementCandidate) []string {
	seen := map[string]bool{}
	var ids []string
	for _, candidate := range candidates {
		if seen[candidate.memory.ID] {
			continue
		}
		seen[candidate.memory.ID] = true
		ids = append(ids, candidate.memory.ID)
	}
	return ids
}

func topicsForBindings(st *domain.State, bindings []domain.Binding) map[string]bool {
	topics := map[string]bool{}
	for _, binding := range bindings {
		if mem := st.Memory(binding.MemoryID); mem != nil {
			topics[mem.Topic] = true
		}
	}
	return topics
}

func topicNames(topics map[string]bool) []string {
	out := make([]string, 0, len(topics))
	for topic := range topics {
		out = append(out, topic)
	}
	sort.Strings(out)
	return out
}

func joinNonEmpty(values []string) string {
	seen := map[string]bool{}
	var out []string
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	if len(out) == 0 {
		return "相关主题"
	}
	return strings.Join(out, "、")
}

func answerNeedsSourceRegeneration(a *domain.Answer, sourceID string) bool {
	for _, sentence := range a.Sentences {
		if sentence.Status == domain.SentenceRejected || sentence.Status == domain.SentenceInvalid {
			continue
		}
		if sentenceUsesSource(sentence.Bindings, sourceID) {
			return true
		}
	}
	return false
}

func sentenceUsesSource(bindings []domain.Binding, sourceID string) bool {
	for _, binding := range bindings {
		if binding.SourceID == sourceID {
			return true
		}
	}
	return false
}

func anyPendingSentence(a *domain.Answer) bool {
	for _, sentence := range a.Sentences {
		if sentence.Status == domain.SentencePending {
			return true
		}
	}
	return false
}

func anyInvalidSentence(a *domain.Answer) bool {
	for _, sentence := range a.Sentences {
		if sentence.Status == domain.SentenceInvalid {
			return true
		}
	}
	return false
}
