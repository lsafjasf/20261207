package service

import (
	"sort"

	"deckflow/internal/domain"
)

// ListDocuments 返回全部研究材料，viewer 可读。
func (s *Service) ListDocuments(c *Caller) ([]*domain.Document, error) {
	if err := s.requireRole(c, domain.RoleViewer); err != nil {
		return nil, err
	}
	s.store.Lock()
	defer s.store.Unlock()

	out := make([]*domain.Document, 0, len(s.store.S().Documents))
	for _, doc := range s.store.S().Documents {
		out = append(out, doc)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

// GetVersion 返回材料版本及其段落原文。
func (s *Service) GetVersion(c *Caller, versionID string) (*domain.DocumentVersion, []*domain.Paragraph, error) {
	if err := s.requireRole(c, domain.RoleViewer); err != nil {
		return nil, nil, err
	}
	s.store.Lock()
	defer s.store.Unlock()

	version, ok := s.store.S().Versions[versionID]
	if !ok {
		return nil, nil, notFound("version", versionID)
	}
	paras := make([]*domain.Paragraph, 0, len(version.ParagraphIDs))
	for _, pid := range version.ParagraphIDs {
		paras = append(paras, s.store.S().Paragraphs[pid])
	}
	return version, paras, nil
}

// ListEvidence 返回证据（含已删除，用于审计与溯源）。
func (s *Service) ListEvidence(c *Caller) ([]*domain.Evidence, error) {
	if err := s.requireRole(c, domain.RoleViewer); err != nil {
		return nil, err
	}
	s.store.Lock()
	defer s.store.Unlock()

	out := make([]*domain.Evidence, 0, len(s.store.S().Evidence))
	for _, ev := range s.store.S().Evidence {
		out = append(out, ev)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

// ListSlides 按序号返回当前演示稿的全部页面。
func (s *Service) ListSlides(c *Caller) ([]*domain.Slide, error) {
	if err := s.requireRole(c, domain.RoleViewer); err != nil {
		return nil, err
	}
	s.store.Lock()
	defer s.store.Unlock()

	deck := s.ensureMainDeck()
	out := make([]*domain.Slide, 0, len(deck.SlideIDs))
	for _, id := range deck.SlideIDs {
		out = append(out, s.store.S().Slides[id])
	}
	return out, nil
}

// GetSlide 返回单页详情。
func (s *Service) GetSlide(c *Caller, slideID string) (*domain.Slide, error) {
	if err := s.requireRole(c, domain.RoleViewer); err != nil {
		return nil, err
	}
	s.store.Lock()
	defer s.store.Unlock()

	slide, ok := s.store.S().Slides[slideID]
	if !ok {
		return nil, notFound("slide", slideID)
	}
	return slide, nil
}

// ListCandidates 返回某页面的 mock 候选及其处理状态。
func (s *Service) ListCandidates(c *Caller, slideID string) ([]*domain.Candidate, error) {
	if err := s.requireRole(c, domain.RoleViewer); err != nil {
		return nil, err
	}
	s.store.Lock()
	defer s.store.Unlock()

	if _, ok := s.store.S().Slides[slideID]; !ok {
		return nil, notFound("slide", slideID)
	}
	out := []*domain.Candidate{}
	for _, cand := range s.store.S().Candidates {
		if cand.SlideID == slideID {
			out = append(out, cand)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

// ListDeliveries 返回历史投递记录。
func (s *Service) ListDeliveries(c *Caller) ([]*domain.DeliveryRecord, error) {
	if err := s.requireRole(c, domain.RoleReviewer); err != nil {
		return nil, err
	}
	s.store.Lock()
	defer s.store.Unlock()

	out := make([]*domain.DeliveryRecord, len(s.store.S().Deliveries))
	copy(out, s.store.S().Deliveries)
	return out, nil
}

// ListAudit 返回审计日志，仅 admin 可读。
func (s *Service) ListAudit(c *Caller) ([]*domain.AuditEntry, error) {
	if err := s.requireRole(c, domain.RoleAdmin); err != nil {
		return nil, err
	}
	s.store.Lock()
	defer s.store.Unlock()

	out := make([]*domain.AuditEntry, len(s.store.S().Audit))
	copy(out, s.store.S().Audit)
	return out, nil
}
