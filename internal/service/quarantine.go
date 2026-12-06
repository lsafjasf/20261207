package service

import (
	"fmt"
	"strings"

	"memoryreview/internal/domain"
)

// VerifyQuarantine records the source and difference-scope checks required for
// a rejected candidate. Checks are additive so two reviewers may complete them
// in separate calls; the item is verified only after both are true.
func (s *Service) VerifyQuarantine(id string, input VerificationInput) (domain.Quarantine, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	input.ReviewerID = strings.TrimSpace(input.ReviewerID)
	input.Note = strings.TrimSpace(input.Note)
	if input.ReviewerID == "" {
		return domain.Quarantine{}, fmt.Errorf("%w: reviewer_id is required", ErrInvalid)
	}
	quarantine, ok := s.state.Quarantines[id]
	if !ok {
		return domain.Quarantine{}, fmt.Errorf("%w: quarantine %s", ErrNotFound, id)
	}
	if quarantine.Status == domain.QuarantineVerified {
		return cloneQuarantine(quarantine), fmt.Errorf("%w: quarantine %s is already verified",
			ErrConflict, quarantine.ID)
	}
	if !input.SourceVerified && !input.DiffVerified {
		return cloneQuarantine(quarantine), fmt.Errorf("%w: at least one verification check is required",
			ErrInvalid)
	}

	quarantine.SourceVerified = quarantine.SourceVerified || input.SourceVerified
	quarantine.DiffVerified = quarantine.DiffVerified || input.DiffVerified
	quarantine.VerifiedBy = input.ReviewerID
	if input.Note != "" {
		if quarantine.VerificationNote == "" {
			quarantine.VerificationNote = input.Note
		} else {
			quarantine.VerificationNote += "\n" + input.Note
		}
	}
	if quarantine.SourceVerified && quarantine.DiffVerified {
		quarantine.Status = domain.QuarantineVerified
		quarantine.VerifiedAt = s.now()
	}
	s.recordEventLocked("quarantine_verification", quarantine.CandidateID, input.ReviewerID,
		fmt.Sprintf("quarantine=%s source_verified=%t diff_verified=%t status=%s",
			quarantine.ID, quarantine.SourceVerified, quarantine.DiffVerified, quarantine.Status))
	result := cloneQuarantine(quarantine)
	if err := s.persistLocked(); err != nil {
		return result, err
	}
	return result, nil
}
