package service

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"memoryreview/internal/domain"
)

func (s *Service) rejectLocked(candidate *domain.Candidate, input DecisionInput) (DecisionResult, error) {
	now := s.now()
	finalExpiry := effectiveExpiry(input, candidate)
	review := domain.ReviewRecord{
		ID:          s.nextIDLocked("review"),
		CandidateID: candidate.ID,
		ReviewerID:  input.ReviewerID,
		Decision:    domain.DecisionReject,
		Comment:     input.Comment,
		ExpiresAt:   finalExpiry,
		Queue:       candidate.Queue,
		DecidedAt:   now,
	}
	s.state.Reviews[review.ID] = &review
	archiveStart := len(s.archives)

	affected := s.relatedPendingCandidatesLocked(candidate)
	invalidated := make([]string, 0, len(affected))
	quarantined := make([]domain.Quarantine, 0, len(affected))
	reason := "review rejected; related candidates invalidated and quarantined for source and diff verification"
	for _, related := range affected {
		if related.ID == candidate.ID {
			related.Status = domain.CandidateRejected
		} else {
			related.Status = domain.CandidateInvalidated
			related.InvalidatedBy = candidate.ID
			invalidated = append(invalidated, related.ID)
		}
		related.ReviewID = review.ID
		related.ReviewComment = review.Comment
		related.ExpiresAt = finalExpiry
		related.UpdatedAt = now
		quarantine := s.quarantineLocked(related, review, reason, now)
		related.QuarantineID = quarantine.ID
		quarantined = append(quarantined, cloneQuarantine(&quarantine))
	}

	s.archiveDecisionLocked(candidate, review, "review_rejected")
	s.recordEventLocked("review_rejected", candidate.ID, input.ReviewerID,
		fmt.Sprintf("invalidated=%d quarantined=%d", len(invalidated), len(quarantined)))
	s.recordEventLocked("candidates_quarantined", candidate.ID, input.ReviewerID,
		"source and diff scope require verification")

	result := DecisionResult{
		Candidate:      reviewItem(candidate),
		Review:         review,
		InvalidatedIDs: invalidated,
		Quarantined:    quarantined,
		Archived:       s.archivesSinceLocked(archiveStart),
	}
	if memory, ok := s.state.Memories[domain.MemoryID(candidate.UserID, candidate.MemoryKey)]; ok {
		result.Memory = memoryValue(memory)
	}
	if err := s.persistLocked(); err != nil {
		return result, err
	}
	return result, nil
}

func (s *Service) relatedPendingCandidatesLocked(source *domain.Candidate) []*domain.Candidate {
	related := make([]*domain.Candidate, 0)
	for _, candidate := range s.state.Candidates {
		if candidate.UserID != source.UserID || candidate.MemoryKey != source.MemoryKey {
			continue
		}
		if candidate.Status != domain.CandidatePending {
			continue
		}
		related = append(related, candidate)
	}
	sort.Slice(related, func(i, j int) bool { return related[i].ID < related[j].ID })
	return related
}

func (s *Service) quarantineLocked(candidate *domain.Candidate, review domain.ReviewRecord, reason string, now time.Time) domain.Quarantine {
	baseline := s.state.Memories[domain.MemoryID(candidate.UserID, candidate.MemoryKey)]
	quarantine := domain.Quarantine{
		ID:          s.nextIDLocked("quar"),
		CandidateID: candidate.ID,
		ReviewID:    review.ID,
		UserID:      candidate.UserID,
		MemoryKey:   candidate.MemoryKey,
		Content:     candidate.Content,
		Source:      candidate.Source,
		Purpose:     candidate.Purpose,
		Reason:      reason,
		DiffScope:   diffScope(candidate, baseline),
		Status:      domain.QuarantineNeedsVerification,
		CreatedAt:   now,
	}
	s.state.Quarantines[quarantine.ID] = &quarantine
	s.recordEventLocked("quarantine_created", candidate.ID, review.ReviewerID,
		fmt.Sprintf("quarantine=%s review=%s", quarantine.ID, review.ID))
	return quarantine
}

func diffScope(candidate *domain.Candidate, baseline *domain.Memory) domain.DiffScope {
	if baseline == nil {
		return domain.DiffScope{
			Kind:            "initial_preference",
			BaselineVersion: 0,
			ChangedFields:   []string{"content", "source", "purpose", "sensitivity", "expires_at"},
			ChangeStart:     0,
			ChangeEnd:       len([]rune(candidate.Content)),
		}
	}
	fields := make([]string, 0, 5)
	if candidate.Content != baseline.Content {
		fields = append(fields, "content")
	}
	if !sameSource(candidate.Source, baseline.Source) {
		fields = append(fields, "source")
	}
	if candidate.Purpose != baseline.Purpose {
		fields = append(fields, "purpose")
	}
	if candidate.Sensitivity != baseline.Sensitivity {
		fields = append(fields, "sensitivity")
	}
	if !candidate.ExpiresAt.IsZero() && !candidate.ExpiresAt.Equal(baseline.ExpiresAt) {
		fields = append(fields, "expires_at")
	}
	scope := domain.DiffScope{
		Kind:            "no_change",
		BaselineVersion: baseline.Version,
		BaselineContent: baseline.Content,
		ChangedFields:   fields,
	}
	if candidate.Content != baseline.Content {
		scope.Kind = "content_change"
		scope.ChangeStart, scope.ChangeEnd = diffBounds(baseline.Content, candidate.Content)
	} else if len(fields) > 0 {
		scope.Kind = "metadata_change"
	}
	return scope
}

func sameSource(left, right domain.SourceRef) bool {
	return left.Kind == right.Kind && left.Ref == right.Ref && left.Excerpt == right.Excerpt
}

func diffBounds(before, after string) (int, int) {
	left := []rune(before)
	right := []rune(after)
	prefix := 0
	for prefix < len(left) && prefix < len(right) &&
		strings.EqualFold(string(left[prefix]), string(right[prefix])) {
		prefix++
	}
	suffix := 0
	for suffix < len(left)-prefix && suffix < len(right)-prefix {
		leftIndex := len(left) - 1 - suffix
		rightIndex := len(right) - 1 - suffix
		if !strings.EqualFold(string(left[leftIndex]), string(right[rightIndex])) {
			break
		}
		suffix++
	}
	return prefix, len(right) - suffix
}
