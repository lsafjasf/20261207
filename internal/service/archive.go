package service

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"memorytrace/internal/domain"
)

func dedupeAnswer(in domain.Answer) (domain.Answer, domain.DedupeReport) {
	out := domain.CloneAnswer(in)
	report := domain.DedupeReport{
		SentencesBefore: len(out.Sentences),
		BindingsBefore:  countBindings(out.Sentences),
	}

	kept := make([]domain.Sentence, 0, len(out.Sentences))
	seenSentence := map[string]bool{}
	for _, sentence := range out.Sentences {
		key := dedupeSentenceKey(sentence)
		if seenSentence[key] {
			report.RemovedSentenceIDs = append(report.RemovedSentenceIDs, sentence.ID)
			continue
		}
		seenSentence[key] = true
		seenBinding := map[string]bool{}
		bindings := make([]domain.Binding, 0, len(sentence.Bindings))
		for _, binding := range sentence.Bindings {
			key := binding.MemoryID + "\x00" + binding.SourceID + "\x00" + binding.Reason
			if seenBinding[key] {
				report.RemovedBindings = append(report.RemovedBindings, domain.BindingRef{
					SentenceID: sentence.ID,
					MemoryID:   binding.MemoryID,
					SourceID:   binding.SourceID,
					Reason:     binding.Reason,
				})
				continue
			}
			seenBinding[key] = true
			bindings = append(bindings, binding)
		}
		sentence.Bindings = bindings
		kept = append(kept, sentence)
	}
	out.Sentences = kept
	report.SentencesAfter = len(out.Sentences)
	report.BindingsAfter = countBindings(out.Sentences)
	return out, report
}

func dedupeSentenceKey(sentence domain.Sentence) string {
	text := strings.TrimSpace(sentence.Text)
	parts := make([]string, 0, len(sentence.Bindings))
	for _, binding := range sentence.Bindings {
		parts = append(parts, binding.MemoryID+"|"+binding.SourceID)
	}
	sort.Strings(parts)
	return text + "\x00" + strings.Join(parts, ",") + "\x00" + string(sentence.Status)
}

func countBindings(sentences []domain.Sentence) int {
	n := 0
	for _, sentence := range sentences {
		n += len(sentence.Bindings)
	}
	return n
}

func (s *Service) archiveAnswerLocked(a *domain.Answer, reason, caller string) *domain.Archive {
	deduped, report := dedupeAnswer(*a)
	now := s.nowLocked()
	archive := &domain.Archive{
		ID:         s.nextIDLocked("ARC"),
		AnswerID:   a.ID,
		Revision:   a.Revision,
		Reason:     reason,
		Caller:     firstNonEmpty(caller, a.Caller),
		ArchivedAt: now,
		LeaseID:    a.LeaseID,
		Answer:     deduped,
		Dedupe:     report,
	}
	if lease := s.state.Lease(a.LeaseID); lease != nil {
		archive.LeaseHolder = lease.Holder
		archive.LeaseStatus = leaseStatusAt(lease, now)
	}
	s.state.Archives = append(s.state.Archives, archive)
	return archive
}

func leaseStatusAt(lease *domain.Lease, now time.Time) string {
	if lease == nil {
		return ""
	}
	if lease.Status == domain.LeaseActive && !now.Before(lease.ExpiresAt) {
		return string(domain.LeaseExpired)
	}
	return string(lease.Status)
}

func (s *Service) ensureAnswerLeaseLocked(a *domain.Answer, now time.Time) *domain.Lease {
	if lease := s.state.Lease(a.LeaseID); lease != nil {
		return lease
	}
	ttl := 30 * time.Minute
	lease := s.acquireLeaseLocked(a.Resource, firstNonEmpty(a.Caller, "anonymous"), "answer-regeneration", now, ttl)
	a.LeaseID = lease.ID
	return lease
}

func (s *Service) releaseLeaseLocked(lease *domain.Lease, actor, reason string, now time.Time) {
	if lease == nil || lease.Status == domain.LeaseReleased {
		return
	}
	lease.Status = domain.LeaseReleased
	lease.ReleasedAt = &now
	lease.ReleasedBy = actor
	lease.ReleaseReason = reason
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func (s *Service) ArchiveAnswer(answerID, actor, reason string) (*domain.Archive, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.state.Answer(answerID)
	if a == nil {
		return nil, fmt.Errorf("%w: answer %s", ErrNotFound, answerID)
	}
	archive := s.archiveAnswerLocked(a, reason, actor)
	s.auditLocked("archive", defaultActor(actor), a.ID, "archive", reason, map[string]any{
		"archive_id": archive.ID,
		"dedupe":     archive.Dedupe,
	})
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneArchive(archive), nil
}
