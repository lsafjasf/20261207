package commit

import (
	"fmt"

	"commitd/internal/store"
)

// ReviewInput records one human review decision.
type ReviewInput struct {
	Reviewer string       `json:"reviewer"`
	Status   ReviewStatus `json:"status"`
	Comment  string       `json:"comment"`
}

// SubmitReview appends a review record. The previous review value is kept
// in ReviewTrail rather than overwritten, so the full review history is
// auditable. An approval moves the proposal to submitted.
func (s *Service) SubmitReview(proposalID string, in ReviewInput) (*Proposal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	p, err := s.mustEditableProposal(proposalID)
	if err != nil {
		return nil, err
	}
	if in.Status != ReviewApproved && in.Status != ReviewRejected {
		return nil, fmt.Errorf("%w: review status must be approved or rejected", ErrValidation)
	}
	from := p.Review
	p.ReviewTrail = append(p.ReviewTrail, ReviewRecord{
		At:        s.now(),
		Reviewer:  in.Reviewer,
		From:      from,
		To:        in.Status,
		Comment:   in.Comment,
		ProposalV: p.Version,
	})
	p.Review = in.Status
	p.UpdatedAt = s.now()
	if in.Status == ReviewApproved && p.Status == ProposalDraft {
		p.Status = ProposalSubmitted
	}
	if in.Status == ReviewRejected && p.Status == ProposalSubmitted {
		p.Status = ProposalDraft
	}
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneProposal(p), nil
}

// ReviewTrail returns the preserved review records for a proposal.
func (s *Service) ReviewTrail(proposalID string) ([]ReviewRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.st.Proposals[proposalID]
	if !ok {
		return nil, fmt.Errorf("%w: proposal %s", ErrNotFound, proposalID)
	}
	return append([]ReviewRecord(nil), p.ReviewTrail...), nil
}

// Archive moves a proposal's human versions and review records into the
// archive JSON file. Old values are copied verbatim; the proposal is
// marked archived but remains readable in both state and archive.
func (s *Service) Archive(proposalID string) (*ArchiveFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	p, ok := s.st.Proposals[proposalID]
	if !ok {
		return nil, fmt.Errorf("%w: proposal %s", ErrNotFound, proposalID)
	}

	var archive ArchiveFile
	if err := s.store.Load(store.ArchiveFileName, &archive); err != nil {
		return nil, err
	}

	// Replace any prior copy of the same proposal so the archive reflects
	// the current preserved values without duplicating entries.
	kept := make([]Proposal, 0, len(archive.Proposals))
	for _, ap := range archive.Proposals {
		if ap.ID != proposalID {
			kept = append(kept, ap)
		}
	}
	p.Status = ProposalArchived
	p.Review = ReviewArchived
	p.UpdatedAt = s.now()
	kept = append(kept, *cloneProposal(p))
	archive.Proposals = kept
	archive.ArchivedAt = s.now()

	if err := s.store.Save(store.ArchiveFileName, archive); err != nil {
		return nil, err
	}
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return &archive, nil
}

// LoadArchive reads the archived human versions and review records.
func (s *Service) LoadArchive() (*ArchiveFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var archive ArchiveFile
	if err := s.store.Load(store.ArchiveFileName, &archive); err != nil {
		return nil, err
	}
	return &archive, nil
}
