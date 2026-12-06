package service

import (
	"fmt"
	"strings"
	"time"

	"memoryreview/internal/domain"
)

// Submit validates and queues a candidate. No candidate can reach long-term
// memory without a subsequent human decision.
func (s *Service) Submit(input CandidateInput) (ReviewItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, err := s.ingestLocked(input)
	if err != nil {
		return ReviewItem{}, err
	}
	if err := s.persistLocked(); err != nil {
		return ReviewItem{}, err
	}
	return item, nil
}

// IngestMock pulls one fuzzy preference from the local fixture and submits it
// to the queue selected by its sensitivity level.
func (s *Service) IngestMock(userID string, index *int) (ReviewItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mock == nil || s.mock.Len() == 0 {
		return ReviewItem{}, fmt.Errorf("%w: local mock has no preferences", ErrNotFound)
	}
	selected := s.state.MockCursor
	if index != nil {
		selected = *index
	}
	if selected < 0 || selected >= s.mock.Len() {
		return ReviewItem{}, fmt.Errorf("%w: mock preference index %d", ErrInvalid, selected)
	}
	entry, err := s.mock.Get(selected)
	if err != nil {
		return ReviewItem{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if strings.TrimSpace(userID) == "" {
		userID = entry.UserID
	}
	input := CandidateInput{
		UserID:          userID,
		MemoryKey:       entry.MemoryKey,
		Content:         entry.Content,
		Source:          entry.Source,
		Purpose:         entry.Purpose,
		Sensitivity:     entry.Sensitivity,
		Ambiguous:       true,
		AmbiguityReason: entry.AmbiguityReason,
	}
	item, err := s.ingestLocked(input)
	if err != nil {
		return ReviewItem{}, err
	}
	s.state.MockCursor = (selected + 1) % s.mock.Len()
	s.recordEventLocked("mock_candidate_ingested", item.CandidateID, "",
		fmt.Sprintf("local fuzzy preference index=%d", selected))
	if err := s.persistLocked(); err != nil {
		return ReviewItem{}, err
	}
	return item, nil
}

func (s *Service) ingestLocked(input CandidateInput) (ReviewItem, error) {
	input.UserID = strings.TrimSpace(input.UserID)
	input.MemoryKey = strings.TrimSpace(input.MemoryKey)
	input.Content = strings.TrimSpace(input.Content)
	input.Purpose = strings.TrimSpace(input.Purpose)
	input.Source.Kind = strings.TrimSpace(input.Source.Kind)
	input.Source.Ref = strings.TrimSpace(input.Source.Ref)
	input.Source.Excerpt = strings.TrimSpace(input.Source.Excerpt)
	input.AmbiguityReason = strings.TrimSpace(input.AmbiguityReason)

	if input.UserID == "" || input.MemoryKey == "" || input.Content == "" {
		return ReviewItem{}, fmt.Errorf("%w: user_id, memory_key and content are required", ErrInvalid)
	}
	if input.Purpose == "" {
		return ReviewItem{}, fmt.Errorf("%w: purpose is required", ErrInvalid)
	}
	if input.Source.Kind == "" || input.Source.Ref == "" {
		return ReviewItem{}, fmt.Errorf("%w: source.kind and source.ref are required", ErrInvalid)
	}
	if input.Source.Excerpt == "" {
		input.Source.Excerpt = input.Content
	}
	if input.Ambiguous && input.AmbiguityReason == "" {
		input.AmbiguityReason = "preference is fuzzy or conditional"
	}

	rawSensitivity := input.Sensitivity
	if strings.TrimSpace(rawSensitivity) == "" {
		rawSensitivity = input.SensitivityLevel
	}
	if strings.TrimSpace(rawSensitivity) == "" {
		rawSensitivity = inferSensitivity(input.Content, input.Purpose)
	}
	sensitivity, err := domain.NormalizeSensitivity(rawSensitivity)
	if err != nil {
		return ReviewItem{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	expiresAt := input.ProposedExpiresAt
	if expiresAt.IsZero() {
		expiresAt = input.ExpiresAt
	}

	now := s.now()
	baseVersion := 0
	if memory, ok := s.state.Memories[domain.MemoryID(input.UserID, input.MemoryKey)]; ok {
		baseVersion = memory.Version
	}
	candidate := &domain.Candidate{
		ID:              s.nextIDLocked("cand"),
		UserID:          input.UserID,
		MemoryKey:       input.MemoryKey,
		Content:         input.Content,
		Source:          input.Source,
		Purpose:         input.Purpose,
		Sensitivity:     sensitivity,
		Queue:           domain.QueueForSensitivity(sensitivity),
		Ambiguous:       input.Ambiguous,
		AmbiguityReason: input.AmbiguityReason,
		BaseVersion:     baseVersion,
		Status:          domain.CandidatePending,
		ExpiresAt:       expiresAt,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	s.state.Candidates[candidate.ID] = candidate
	s.recordEventLocked("candidate_queued", candidate.ID, "",
		fmt.Sprintf("queue=%s sensitivity=%s base_version=%d",
			candidate.Queue, candidate.Sensitivity, candidate.BaseVersion))
	return reviewItem(candidate), nil
}

func inferSensitivity(content, purpose string) string {
	text := strings.ToLower(content + " " + purpose)
	highSignals := []string{
		"health", "medical", "medication", "allergy", "pregnan",
		"religio", "politic", "sexual", "finance", "financial",
		"password", "credential", "biometric", "ethnic",
		"健康", "医疗", "药物", "过敏", "怀孕", "宗教", "政治",
		"性取向", "财务", "密码", "生物识别", "种族",
	}
	for _, signal := range highSignals {
		if strings.Contains(text, signal) {
			return domain.SensitivityHigh
		}
	}
	// Unspecified preferences are still reviewed conservatively.
	return domain.SensitivityMedium
}

func normalizeDecision(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case domain.DecisionApprove, "approved":
		return domain.DecisionApprove, nil
	case domain.DecisionReject, "rejected":
		return domain.DecisionReject, nil
	default:
		return "", fmt.Errorf("%w: decision must be approve or reject", ErrInvalid)
	}
}

func candidateForDecision(state *domain.State, id string) (*domain.Candidate, error) {
	candidate, ok := state.Candidates[id]
	if !ok {
		return nil, fmt.Errorf("%w: candidate %s", ErrNotFound, id)
	}
	if candidate.Status != domain.CandidatePending {
		return candidate, fmt.Errorf("%w: candidate %s is already %s",
			ErrConflict, candidate.ID, candidate.Status)
	}
	return candidate, nil
}

func effectiveExpiry(input DecisionInput, candidate *domain.Candidate) time.Time {
	if !input.ExpiresAt.IsZero() {
		return input.ExpiresAt
	}
	return candidate.ExpiresAt
}
