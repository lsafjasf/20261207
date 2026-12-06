package service

import (
	"time"

	"deckflow/internal/domain"
)

type CreateSlideRequest struct {
	Title        string `json:"title"`
	SpeakerNotes string `json:"speaker_notes"`
}

// CreateSlide 在当前演示稿末尾新增一页。
func (s *Service) CreateSlide(c *Caller, req CreateSlideRequest) (*domain.Slide, error) {
	if err := s.requireRole(c, domain.RoleEditor); err != nil {
		return nil, err
	}
	if _, err := s.requireStage(domain.StageDraft); err != nil {
		return nil, err
	}
	s.store.Lock()
	defer s.store.Unlock()

	deck := s.ensureMainDeck()
	now := s.store.timeNow()
	slide := &domain.Slide{
		ID:             s.store.nextID("sld"),
		Ordinal:        len(deck.SlideIDs),
		Title:          req.Title,
		SpeakerNotes:   req.SpeakerNotes,
		ClaimIDs:       []string{},
		BoundVersion:   "",
		ContentVersion: 1,
		Status:         domain.SlideDraft,
		UpdatedAt:      now,
	}
	s.store.S().Slides[slide.ID] = slide
	deck.SlideIDs = append(deck.SlideIDs, slide.ID)
	deck.UpdatedAt = now
	s.store.appendAudit("slide.create", c.Name, c.Role, slide.ID, "")
	if err := s.store.persist(); err != nil {
		return nil, err
	}
	return slide, nil
}

type UpdateSlideRequest struct {
	Title        *string `json:"title"`
	SpeakerNotes *string `json:"speaker_notes"`
	CandidateID  string  `json:"candidate_id,omitempty"`
}

// UpdateSlide 逐页调整内容，每次人工改写都留下 Rewrite 记录。
func (s *Service) UpdateSlide(c *Caller, slideID string, req UpdateSlideRequest) (*domain.Slide, error) {
	if err := s.requireRole(c, domain.RoleEditor); err != nil {
		return nil, err
	}
	if _, err := s.requireStage(domain.StageDraft); err != nil {
		return nil, err
	}
	if req.Title == nil && req.SpeakerNotes == nil {
		return nil, badRequest("invalid_slide", "nothing to update")
	}
	s.store.Lock()
	defer s.store.Unlock()

	slide, err := s.editableSlide(slideID)
	if err != nil {
		return nil, err
	}
	if req.CandidateID != "" {
		cand, ok := s.store.S().Candidates[req.CandidateID]
		if !ok || cand.SlideID != slide.ID {
			return nil, badRequest("candidate_mismatch", "candidate does not belong to this slide")
		}
	}
	now := s.store.timeNow()
	if req.Title != nil && *req.Title != slide.Title {
		s.recordRewrite(slide, "title", slide.Title, *req.Title, req.CandidateID, c, now)
		slide.Title = *req.Title
	}
	if req.SpeakerNotes != nil && *req.SpeakerNotes != slide.SpeakerNotes {
		s.recordRewrite(slide, "speaker_notes", slide.SpeakerNotes, *req.SpeakerNotes, req.CandidateID, c, now)
		slide.SpeakerNotes = *req.SpeakerNotes
	}
	slide.ContentVersion++
	slide.UpdatedAt = now
	s.store.appendAudit("slide.update", c.Name, c.Role, slide.ID,
		"content version "+itoa(slide.ContentVersion))
	if err := s.store.persist(); err != nil {
		return nil, err
	}
	return slide, nil
}

// recordRewrite 写一条人工改写，可选关联 mock 候选。
func (s *Service) recordRewrite(slide *domain.Slide, field, from, to, candidateID string, c *Caller, now time.Time) {
	rw := &domain.Rewrite{
		ID:          s.store.nextID("rwt"),
		SlideID:     slide.ID,
		Field:       field,
		FromText:    from,
		ToText:      to,
		CandidateID: candidateID,
		Caller:      c.Name,
		CreatedAt:   now,
	}
	s.store.S().Rewrites[rw.ID] = rw
}

// ConfirmSlide 逐页确认，确认后的页面被锁定，直到材料更新触发 reopen。
func (s *Service) ConfirmSlide(c *Caller, slideID string) (*domain.Slide, error) {
	if err := s.requireRole(c, domain.RoleReviewer); err != nil {
		return nil, err
	}
	if _, err := s.requireStage(domain.StageReview); err != nil {
		return nil, err
	}
	s.store.Lock()
	defer s.store.Unlock()

	slide, ok := s.store.S().Slides[slideID]
	if !ok {
		return nil, notFound("slide", slideID)
	}
	if len(slide.ClaimIDs) == 0 {
		return nil, unprocessable("slide_without_claim", "a slide needs at least one claim before confirmation")
	}
	if bad := s.slideUnsupportedClaims(slide); len(bad) > 0 {
		return nil, unprocessable("unsupported_claims", "slide has unsupported claims: "+joinIDs(bad))
	}
	slide.Status = domain.SlideConfirmed
	slide.UpdatedAt = s.store.timeNow()
	s.store.appendAudit("slide.confirm", c.Name, c.Role, slide.ID, "")
	if err := s.store.persist(); err != nil {
		return nil, err
	}
	return slide, nil
}

// ReopenSlide 手动重开页面以便逐页调整。
func (s *Service) ReopenSlide(c *Caller, slideID string) (*domain.Slide, error) {
	if err := s.requireRole(c, domain.RoleEditor); err != nil {
		return nil, err
	}
	if _, err := s.requireMinStage(domain.StageReview); err != nil {
		return nil, err
	}
	s.store.Lock()
	defer s.store.Unlock()

	slide, ok := s.store.S().Slides[slideID]
	if !ok {
		return nil, notFound("slide", slideID)
	}
	slide.Status = domain.SlideReopened
	slide.UpdatedAt = s.store.timeNow()
	s.store.appendAudit("slide.reopen", c.Name, c.Role, slide.ID, "")
	if err := s.store.persist(); err != nil {
		return nil, err
	}
	return slide, nil
}

// slideUnsupportedClaims 返回页面内所有失效主张 ID。
func (s *Service) slideUnsupportedClaims(slide *domain.Slide) []string {
	bad := []string{}
	for _, id := range slide.ClaimIDs {
		if claim, ok := s.store.S().Claims[id]; ok && claim.Status == domain.ClaimUnsupported {
			bad = append(bad, id)
		}
	}
	return bad
}

func joinIDs(ids []string) string {
	out := ""
	for i, id := range ids {
		if i > 0 {
			out += ","
		}
		out += id
	}
	return out
}
