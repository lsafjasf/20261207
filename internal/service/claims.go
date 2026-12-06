package service

import (
	"deckflow/internal/domain"
)

type CreateClaimRequest struct {
	SlideID    string `json:"slide_id"`
	Text       string `json:"text"`
	EvidenceID string `json:"evidence_id"`
}

// CreateClaim 在页面下创建主张，并强绑定有效证据及其文档版本。
func (s *Service) CreateClaim(c *Caller, req CreateClaimRequest) (*domain.Claim, error) {
	if err := s.requireRole(c, domain.RoleEditor); err != nil {
		return nil, err
	}
	if _, err := s.requireStage(domain.StageDraft); err != nil {
		return nil, err
	}
	if req.SlideID == "" || req.Text == "" || req.EvidenceID == "" {
		return nil, badRequest("invalid_claim", "slide_id, text and evidence_id are required")
	}
	s.store.Lock()
	defer s.store.Unlock()

	slide, err := s.editableSlide(req.SlideID)
	if err != nil {
		return nil, err
	}
	ev, ok := s.store.S().Evidence[req.EvidenceID]
	if !ok {
		return nil, notFound("evidence", req.EvidenceID)
	}
	if !ev.Alive {
		return nil, unprocessable("evidence_unavailable", "cannot bind a claim to deleted evidence")
	}
	now := s.store.timeNow()
	claim := &domain.Claim{
		ID:           s.store.nextID("clm"),
		Text:         req.Text,
		EvidenceID:   ev.ID,
		BoundVersion: ev.VersionID,
		Status:       domain.ClaimSupported,
		CreatedBy:    c.Name,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	s.store.S().Claims[claim.ID] = claim
	slide.ClaimIDs = append(slide.ClaimIDs, claim.ID)
	slide.BoundVersion = ev.VersionID
	slide.UpdatedAt = now
	s.store.appendAudit("claim.create", c.Name, c.Role, claim.ID, "slide "+slide.ID)
	if err := s.store.persist(); err != nil {
		return nil, err
	}
	return claim, nil
}

type RebindClaimRequest struct {
	EvidenceID string `json:"evidence_id"`
}

// RebindClaim 把主张重新绑定到有效证据，用于修复失效主张或逐页调整。
func (s *Service) RebindClaim(c *Caller, claimID string, req RebindClaimRequest) (*domain.Claim, error) {
	if err := s.requireRole(c, domain.RoleEditor); err != nil {
		return nil, err
	}
	if _, err := s.requireMinStage(domain.StageDraft); err != nil {
		return nil, err
	}
	if req.EvidenceID == "" {
		return nil, badRequest("invalid_claim", "evidence_id is required")
	}
	s.store.Lock()
	defer s.store.Unlock()

	claim, ok := s.store.S().Claims[claimID]
	if !ok {
		return nil, notFound("claim", claimID)
	}
	if !s.claimInEditableSlide(claim.ID) {
		return nil, conflict("slide_confirmed", "claim belongs to a confirmed slide; reopen it first")
	}
	ev, ok := s.store.S().Evidence[req.EvidenceID]
	if !ok {
		return nil, notFound("evidence", req.EvidenceID)
	}
	if !ev.Alive {
		return nil, unprocessable("evidence_unavailable", "cannot rebind a claim to deleted evidence")
	}
	now := s.store.timeNow()
	claim.EvidenceID = ev.ID
	claim.BoundVersion = ev.VersionID
	claim.Status = domain.ClaimSupported
	claim.Reason = ""
	claim.UpdatedAt = now
	s.syncSlideBoundVersion(claim.ID, ev.VersionID)
	s.store.appendAudit("claim.rebind", c.Name, c.Role, claim.ID, "evidence "+ev.ID)
	if err := s.store.persist(); err != nil {
		return nil, err
	}
	return claim, nil
}

// syncSlideBoundVersion 把主张所属页面的绑定版本刷新为最新证据版本。
func (s *Service) syncSlideBoundVersion(claimID, versionID string) {
	for _, slide := range s.store.S().Slides {
		for _, id := range slide.ClaimIDs {
			if id == claimID {
				slide.BoundVersion = versionID
				slide.UpdatedAt = s.store.timeNow()
				return
			}
		}
	}
}

// claimInEditableSlide 判断主张所属页面当前是否允许编辑。
func (s *Service) claimInEditableSlide(claimID string) bool {
	for _, slide := range s.store.S().Slides {
		for _, id := range slide.ClaimIDs {
			if id == claimID {
				return slide.Status != domain.SlideConfirmed
			}
		}
	}
	return false
}
