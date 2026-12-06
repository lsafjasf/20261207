package service

import (
	"deckflow/internal/domain"
)

const MainDeckID = "deck_main"

// Caller 表示经请求头解析出的调用方身份。
type Caller struct {
	Name string
	Role domain.Role
}

// Service 承载全部业务规则，状态持久化委托给 Store。
type Service struct {
	store *Store
}

func New(store *Store) *Service {
	return &Service{store: store}
}

// ensureMainDeck 在首次使用时创建处于 ingest 阶段的默认演示稿。
func (s *Service) ensureMainDeck() *domain.Deck {
	if d, ok := s.store.S().Decks[MainDeckID]; ok {
		return d
	}
	now := s.store.timeNow()
	deck := &domain.Deck{
		ID:        MainDeckID,
		Title:     "未命名演示稿",
		SlideIDs:  []string{},
		Stage:     domain.StageIngest,
		UpdatedAt: now,
	}
	s.store.S().Decks[MainDeckID] = deck
	return deck
}

// requireRole 校验调用方角色是否达到最低级别。
func (s *Service) requireRole(c *Caller, min domain.Role) error {
	if c == nil || c.Name == "" || !c.Role.Valid() {
		return unauthorized()
	}
	if c.Role.Level() < min.Level() {
		return forbidden("perform this action")
	}
	return nil
}

// requireStage 校验默认演示稿已进入所需阶段（操作按步骤开放）。
func (s *Service) requireStage(required domain.Stage) (*domain.Deck, error) {
	deck := s.ensureMainDeck()
	if deck.Stage.Order() < required.Order() {
		return nil, stageClosed("action", string(deck.Stage), string(required))
	}
	return deck, nil
}

// requireMinStage 与 requireStage 同义，显式表达“达到最低阶段后持续开放”，
// 供材料更新、证据删除等在后续阶段仍可执行的修复操作使用。
func (s *Service) requireMinStage(required domain.Stage) (*domain.Deck, error) {
	return s.requireStage(required)
}

// editableSlide 取出幻灯片并确认其未被锁定（confirmed 页面须先 reopen）。
func (s *Service) editableSlide(id string) (*domain.Slide, error) {
	slide, ok := s.store.S().Slides[id]
	if !ok {
		return nil, notFound("slide", id)
	}
	if slide.Status == domain.SlideConfirmed {
		return nil, conflict("slide_confirmed", "slide is confirmed; reopen it before editing")
	}
	return slide, nil
}
