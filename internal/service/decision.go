package service

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"memoryreview/internal/domain"
)

// Decide applies exactly one human decision. The version check and write happen
// under the same mutex, so concurrent reviewers cannot create two versions.
func (s *Service) Decide(candidateID string, input DecisionInput) (DecisionResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	input.ReviewerID = strings.TrimSpace(input.ReviewerID)
	input.Comment = strings.TrimSpace(input.Comment)
	if input.ReviewerID == "" {
		return DecisionResult{}, fmt.Errorf("%w: reviewer_id is required", ErrInvalid)
	}
	if input.Comment == "" {
		return DecisionResult{}, fmt.Errorf("%w: review comment is required", ErrInvalid)
	}
	decision, err := normalizeDecision(input.Decision)
	if err != nil {
		return DecisionResult{}, err
	}
	candidate, err := candidateForDecision(s.state, candidateID)
	if err != nil {
		result := DecisionResult{}
		if candidate != nil {
			result.Candidate = reviewItem(candidate)
		}
		return result, err
	}
	if decision == domain.DecisionApprove {
		return s.approveLocked(candidate, input)
	}
	return s.rejectLocked(candidate, input)
}

func (s *Service) approveLocked(candidate *domain.Candidate, input DecisionInput) (DecisionResult, error) {
	now := s.now()
	memoryID := domain.MemoryID(candidate.UserID, candidate.MemoryKey)
	current, hasCurrent := s.state.Memories[memoryID]
	currentVersion := 0
	if hasCurrent {
		currentVersion = current.Version
	}

	// This version fence gives concurrent approvals one winner. The next
	// approval observes the version written by the first and becomes stale.
	if currentVersion != candidate.BaseVersion {
		candidate.Status = domain.CandidateInvalidated
		if hasCurrent {
			candidate.InvalidatedBy = current.CandidateID
		}
		candidate.UpdatedAt = now
		s.recordEventLocked("candidate_invalidated", candidate.ID, input.ReviewerID,
			fmt.Sprintf("base_version=%d current_version=%d", candidate.BaseVersion, currentVersion))
		result := DecisionResult{Candidate: reviewItem(candidate)}
		if err := s.persistLocked(); err != nil {
			return result, err
		}
		return result, fmt.Errorf("%w: candidate %s was created at version %d, current version is %d",
			ErrConflict, candidate.ID, candidate.BaseVersion, currentVersion)
	}

	finalExpiry := effectiveExpiry(input, candidate)
	review := domain.ReviewRecord{
		ID:          s.nextIDLocked("review"),
		CandidateID: candidate.ID,
		ReviewerID:  input.ReviewerID,
		Decision:    domain.DecisionApprove,
		Comment:     input.Comment,
		ExpiresAt:   finalExpiry,
		Queue:       candidate.Queue,
		DecidedAt:   now,
	}
	s.state.Reviews[review.ID] = &review
	archiveStart := len(s.archives)

	if hasCurrent {
		s.archiveMemoryLocked(current, "superseded_by_review_approval", now)
	}
	newMemory := &domain.Memory{
		UserID:      candidate.UserID,
		MemoryKey:   candidate.MemoryKey,
		Content:     candidate.Content,
		Version:     candidate.BaseVersion + 1,
		CandidateID: candidate.ID,
		Source:      candidate.Source,
		Purpose:     candidate.Purpose,
		Sensitivity: candidate.Sensitivity,
		Review:      review,
		ExpiresAt:   finalExpiry,
		UpdatedAt:   now,
	}
	s.state.Memories[memoryID] = newMemory

	candidate.Status = domain.CandidateApproved
	candidate.ReviewID = review.ID
	candidate.ReviewComment = review.Comment
	candidate.ExpiresAt = finalExpiry
	candidate.UpdatedAt = now

	invalidated := s.invalidateSiblingsLocked(candidate, input.ReviewerID, now)
	s.archiveDecisionLocked(candidate, review, "review_approved")
	s.recordEventLocked("review_approved", candidate.ID, input.ReviewerID,
		fmt.Sprintf("active_version=%d queue=%s", newMemory.Version, candidate.Queue))

	result := DecisionResult{
		Candidate:      reviewItem(candidate),
		Memory:         memoryValue(newMemory),
		Review:         review,
		InvalidatedIDs: invalidated,
		Archived:       s.archivesSinceLocked(archiveStart),
	}
	if err := s.persistLocked(); err != nil {
		return result, err
	}
	return result, nil
}

func (s *Service) invalidateSiblingsLocked(winner *domain.Candidate, reviewerID string, now time.Time) []string {
	ids := make([]string, 0)
	for _, candidate := range s.state.Candidates {
		if candidate.ID == winner.ID || candidate.Status != domain.CandidatePending {
			continue
		}
		if candidate.UserID != winner.UserID || candidate.MemoryKey != winner.MemoryKey {
			continue
		}
		// Candidates created against a newer base remain eligible for the next
		// review. All same-or-older-base siblings lose the race.
		if candidate.BaseVersion > winner.BaseVersion {
			continue
		}
		candidate.Status = domain.CandidateInvalidated
		candidate.InvalidatedBy = winner.ID
		candidate.UpdatedAt = now
		ids = append(ids, candidate.ID)
		s.recordEventLocked("candidate_invalidated", candidate.ID, reviewerID,
			"superseded by approved candidate "+winner.ID)
	}
	sort.Strings(ids)
	return ids
}

func (s *Service) archiveMemoryLocked(memory *domain.Memory, reason string, now time.Time) {
	old := cloneMemory(memory)
	s.archives = append(s.archives, domain.ArchiveRecord{
		ID:                     s.nextIDLocked("arc"),
		RecordType:             "memory_version",
		CandidateID:            memory.CandidateID,
		UserID:                 memory.UserID,
		MemoryKey:              memory.MemoryKey,
		Version:                memory.Version,
		Reason:                 reason,
		Source:                 memory.Source,
		Purpose:                memory.Purpose,
		ReviewComment:          memory.Review.Comment,
		ExpiresAt:              memory.ExpiresAt,
		PreviousReviewComment:  memory.Review.Comment,
		PreviousExpiresAt:      memory.ExpiresAt,
		PreservedReviewComment: memory.Review.Comment,
		PreservedExpiresAt:     memory.ExpiresAt,
		Memory:                 &old,
		At:                     now,
	})
}

func (s *Service) archiveDecisionLocked(candidate *domain.Candidate, review domain.ReviewRecord, reason string) {
	s.archives = append(s.archives, domain.ArchiveRecord{
		ID:            s.nextIDLocked("arc"),
		RecordType:    "review_decision",
		CandidateID:   candidate.ID,
		UserID:        candidate.UserID,
		MemoryKey:     candidate.MemoryKey,
		Version:       candidate.BaseVersion + 1,
		Reason:        reason,
		Source:        candidate.Source,
		Purpose:       candidate.Purpose,
		ReviewComment: review.Comment,
		ExpiresAt:     review.ExpiresAt,
		At:            review.DecidedAt,
	})
}

func (s *Service) archivesSinceLocked(start int) []domain.ArchiveRecord {
	if start < 0 || start > len(s.archives) {
		return nil
	}
	out := make([]domain.ArchiveRecord, 0, len(s.archives)-start)
	for _, record := range s.archives[start:] {
		out = append(out, cloneArchive(record))
	}
	return out
}
