package service

import (
	"deckflow/internal/domain"
)

const mockProvider = "local-mock"

// validCandidateKind 限定 mock 仅产出标题或讲稿两类候选。
func validCandidateKind(kind string) bool {
	return kind == "title" || kind == "speaker_notes"
}

// GenerateCandidates 调用本地 mock，为指定页面生成标题/讲稿候选。
func (s *Service) GenerateCandidates(c *Caller, slideID, kind string) ([]*domain.Candidate, error) {
	if err := s.requireRole(c, domain.RoleEditor); err != nil {
		return nil, err
	}
	if _, err := s.requireStage(domain.StageDraft); err != nil {
		return nil, err
	}
	if !validCandidateKind(kind) {
		return nil, badRequest("invalid_kind", "kind must be title or speaker_notes")
	}
	s.store.Lock()
	defer s.store.Unlock()

	slide, ok := s.store.S().Slides[slideID]
	if !ok {
		return nil, notFound("slide", slideID)
	}
	now := s.store.timeNow()
	texts := s.localMock(slide, kind)
	out := make([]*domain.Candidate, 0, len(texts))
	for _, text := range texts {
		cand := &domain.Candidate{
			ID:        s.store.nextID("cnd"),
			SlideID:   slide.ID,
			Kind:      kind,
			Text:      text,
			Source:    mockProvider,
			Status:    domain.CandidateProposed,
			Caller:    c.Name,
			CreatedAt: now,
		}
		s.store.S().Candidates[cand.ID] = cand
		out = append(out, cand)
	}
	s.store.appendAudit("candidate.generate", c.Name, c.Role, slide.ID,
		kind+" x"+itoa(len(out)))
	if err := s.store.persist(); err != nil {
		return nil, err
	}
	return out, nil
}

// localMock 是纯本地、无外部网络的候选生成器，基于页面现有内容与证据文本。
func (s *Service) localMock(slide *domain.Slide, kind string) []string {
	evidenceText := s.slideEvidenceDigest(slide)
	switch kind {
	case "title":
		base := slide.Title
		if base == "" {
			base = "未命名页面"
		}
		return []string{
			base + "（要点版）",
			"基于证据的结论：" + truncate(evidenceText, 18),
			base + "｜证据驱动",
		}
	default:
		return []string{
			"讲解时先给出结论，再引用原文：" + truncate(evidenceText, 40),
			"本页主张由 " + itoa(len(slide.ClaimIDs)) + " 条证据支撑，逐条说明来源段落。",
			"提醒：若证据被删除，本页主张需重新绑定后才能发布。",
		}
	}
}

// slideEvidenceDigest 汇总页面有效证据引用文本，作为 mock 的本地素材。
func (s *Service) slideEvidenceDigest(slide *domain.Slide) string {
	digest := ""
	for _, claimID := range slide.ClaimIDs {
		claim, ok := s.store.S().Claims[claimID]
		if !ok {
			continue
		}
		if ev, ok := s.store.S().Evidence[claim.EvidenceID]; ok && ev.Alive {
			if digest != "" {
				digest += " / "
			}
			digest += ev.Quote
		}
	}
	if digest == "" {
		digest = slide.Title
	}
	return digest
}

type HandleCandidateRequest struct {
	Accept bool    `json:"accept"`
	Text   *string `json:"text,omitempty"`
}

// HandleCandidate 记录人工对候选的采纳/拒绝；采纳时同步改写页面内容并留痕。
func (s *Service) HandleCandidate(c *Caller, candidateID string, req HandleCandidateRequest) (*domain.Candidate, error) {
	if err := s.requireRole(c, domain.RoleEditor); err != nil {
		return nil, err
	}
	if _, err := s.requireStage(domain.StageDraft); err != nil {
		return nil, err
	}
	s.store.Lock()
	defer s.store.Unlock()

	cand, ok := s.store.S().Candidates[candidateID]
	if !ok {
		return nil, notFound("candidate", candidateID)
	}
	if cand.Status != domain.CandidateProposed {
		return nil, conflict("candidate_handled", "candidate already accepted or rejected")
	}
	slide, err := s.editableSlide(cand.SlideID)
	if err != nil {
		return nil, err
	}
	now := s.store.timeNow()
	cand.HandledAt = now
	if !req.Accept {
		cand.Status = domain.CandidateRejected
		s.store.appendAudit("candidate.reject", c.Name, c.Role, cand.ID, "")
		if err := s.store.persist(); err != nil {
			return nil, err
		}
		return cand, nil
	}

	text := cand.Text
	if req.Text != nil && *req.Text != "" {
		text = *req.Text
	}
	if cand.Kind == "title" {
		s.recordRewrite(slide, "title", slide.Title, text, cand.ID, c, now)
		slide.Title = text
	} else {
		s.recordRewrite(slide, "speaker_notes", slide.SpeakerNotes, text, cand.ID, c, now)
		slide.SpeakerNotes = text
	}
	slide.ContentVersion++
	slide.UpdatedAt = now
	cand.Status = domain.CandidateAccepted
	s.store.appendAudit("candidate.accept", c.Name, c.Role, cand.ID, "slide "+slide.ID)
	if err := s.store.persist(); err != nil {
		return nil, err
	}
	return cand, nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
