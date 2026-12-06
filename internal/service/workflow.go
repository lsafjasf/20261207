package service

import (
	"deckflow/internal/domain"
)

// WorkflowView 描述当前阶段、可执行操作与阻断发布的问题。
type WorkflowView struct {
	DeckID            string   `json:"deck_id"`
	Stage             string   `json:"stage"`
	StageOrder        int      `json:"stage_order"`
	AvailableActions  []string `json:"available_actions"`
	Slides            int      `json:"slides"`
	ConfirmedSlides   int      `json:"confirmed_slides"`
	ReopenedSlides    int      `json:"reopened_slides"`
	UnsupportedClaims []string `json:"unsupported_claims"`
	Blockers          []string `json:"blockers"`
}

// GetWorkflow 返回工作流状态与按当前阶段开放的操作列表。
func (s *Service) GetWorkflow(c *Caller) (*WorkflowView, error) {
	if err := s.requireRole(c, domain.RoleViewer); err != nil {
		return nil, err
	}
	s.store.Lock()
	defer s.store.Unlock()

	deck := s.ensureMainDeck()
	view := &WorkflowView{
		DeckID:            deck.ID,
		Stage:             string(deck.Stage),
		StageOrder:        deck.Stage.Order(),
		AvailableActions:  actionsForStage(deck.Stage),
		UnsupportedClaims: []string{},
		Blockers:          []string{},
	}
	for _, id := range deck.SlideIDs {
		slide := s.store.S().Slides[id]
		view.Slides++
		if slide.Status == domain.SlideConfirmed {
			view.ConfirmedSlides++
		}
		if slide.Status == domain.SlideReopened {
			view.ReopenedSlides++
		}
		for _, claimID := range slide.ClaimIDs {
			if claim := s.store.S().Claims[claimID]; claim != nil && claim.Status == domain.ClaimUnsupported {
				view.UnsupportedClaims = append(view.UnsupportedClaims, claimID)
			}
		}
	}
	if len(view.UnsupportedClaims) > 0 {
		view.Blockers = append(view.Blockers, "存在失去证据支撑的主张，必须重新绑定后才能确认/发布")
	}
	if view.ReopenedSlides > 0 {
		view.Blockers = append(view.Blockers, "存在因材料更新被重开的页面，需逐页调整并重新确认")
	}
	return view, nil
}

// AdvanceStage 推进到下一工作流阶段，推进前执行该阶段的门禁校验。
func (s *Service) AdvanceStage(c *Caller) (*domain.Deck, error) {
	if err := s.requireRole(c, domain.RoleAdmin); err != nil {
		return nil, err
	}
	s.store.Lock()
	defer s.store.Unlock()

	deck := s.ensureMainDeck()
	if err := s.checkStageGate(deck); err != nil {
		return nil, err
	}
	next, ok := nextStage(deck.Stage)
	if !ok {
		return nil, conflict("stage_terminal", "already at publish stage")
	}
	deck.Stage = next
	deck.UpdatedAt = s.store.timeNow()
	s.store.appendAudit("workflow.advance", c.Name, c.Role, deck.ID, "stage "+string(next))
	if err := s.store.persist(); err != nil {
		return nil, err
	}
	return deck, nil
}

// checkStageGate 校验当前阶段是否满足进入下一阶段的条件。
func (s *Service) checkStageGate(deck *domain.Deck) error {
	switch deck.Stage {
	case domain.StageIngest:
		if len(s.store.S().Documents) == 0 {
			return unprocessable("gate_ingest", "至少需要接入一份研究材料")
		}
	case domain.StageEvidence:
		alive := 0
		for _, ev := range s.store.S().Evidence {
			if ev.Alive {
				alive++
			}
		}
		if alive == 0 {
			return unprocessable("gate_evidence", "至少需要一条有效证据")
		}
	case domain.StageDraft:
		if len(deck.SlideIDs) == 0 {
			return unprocessable("gate_draft", "至少需要一页幻灯片")
		}
		for _, id := range deck.SlideIDs {
			slide := s.store.S().Slides[id]
			if len(slide.ClaimIDs) == 0 {
				return unprocessable("gate_draft", "存在没有主张的页面: "+id)
			}
		}
	case domain.StageReview:
		for _, id := range deck.SlideIDs {
			slide := s.store.S().Slides[id]
			if slide.Status != domain.SlideConfirmed {
				return unprocessable("gate_review", "页面尚未全部确认: "+id)
			}
			if bad := s.slideUnsupportedClaims(slide); len(bad) > 0 {
				return unprocessable("gate_review", "页面存在失效主张: "+id)
			}
		}
	}
	return nil
}

func nextStage(current domain.Stage) (domain.Stage, bool) {
	order := []domain.Stage{
		domain.StageIngest,
		domain.StageEvidence,
		domain.StageDraft,
		domain.StageReview,
		domain.StagePublish,
	}
	for i, st := range order {
		if st == current && i+1 < len(order) {
			return order[i+1], true
		}
	}
	return "", false
}

// actionsForStage 列出某阶段开放的写操作，体现“按步骤开放”。
func actionsForStage(stage domain.Stage) []string {
	switch stage {
	case domain.StageIngest:
		return []string{"document.ingest", "document.update", "workflow.advance"}
	case domain.StageEvidence:
		return []string{"document.update", "evidence.create", "evidence.delete", "workflow.advance"}
	case domain.StageDraft:
		return []string{
			"document.update", "slide.create", "slide.update", "slide.reopen",
			"claim.create", "claim.rebind", "candidate.generate", "candidate.handle",
			"workflow.advance",
		}
	case domain.StageReview:
		return []string{
			"document.update", "slide.confirm", "slide.reopen", "claim.rebind",
			"delivery.citations", "delivery.rewrites", "workflow.advance",
		}
	case domain.StagePublish:
		return []string{"delivery.snapshot"}
	default:
		return []string{}
	}
}
