package service

import (
	"errors"

	"notescribe/internal/auth"
	"notescribe/internal/model"
)

// PageView 是按当前权限脱敏后的页面聚合视图。
type PageView struct {
	Page     model.Page         `json:"page"`
	Words    []model.Word       `json:"words"`
	Failures []model.Failure    `json:"failures,omitempty"`
	Manual   []model.ManualWord `json:"manualWords,omitempty"`
}

// ListPages 返回页面列表（viewer 也可访问，但图像路径按角色隐藏）。
func (s *Service) ListPages(u auth.User) ([]model.Page, error) {
	s.store.RLock()
	defer s.store.RUnlock()
	pages, err := s.store.LoadPages()
	if err != nil {
		return nil, err
	}
	out := make([]model.Page, 0, len(pages))
	for _, p := range pages {
		out = append(out, redactPage(p, u))
	}
	return out, nil
}

// GetPage 返回页面详情，包含按权限过滤后的词条、失败与人工词。
func (s *Service) GetPage(u auth.User, pageID string) (*PageView, error) {
	s.store.RLock()
	defer s.store.RUnlock()

	pages, err := s.store.LoadPages()
	if err != nil {
		return nil, err
	}
	page := findPage(pages, pageID)
	if page == nil {
		return nil, ErrNotFound
	}
	words, err := s.store.LoadWords()
	if err != nil {
		return nil, err
	}
	view := &PageView{Page: redactPage(*page, u), Words: []model.Word{}}
	for _, w := range pageWords(words, pageID) {
		view.Words = append(view.Words, redactWord(w, u))
	}
	if auth.CanReadFailure(u) {
		failures, fErr := s.store.LoadFailures()
		if fErr != nil {
			return nil, fErr
		}
		for _, f := range failures {
			if f.PageID == pageID {
				view.Failures = append(view.Failures, f)
			}
		}
	}
	if auth.CanReadManual(u) {
		manual, mErr := s.store.LoadManualWords()
		if mErr != nil {
			return nil, mErr
		}
		for _, m := range manual {
			if m.PageID == pageID {
				view.Manual = append(view.Manual, m)
			}
		}
	}
	return view, nil
}

// PendingWords 给出逐阶段审批入口中待确认的词条。
func (s *Service) PendingWords(u auth.User, pageID string) ([]model.Word, error) {
	if !auth.CanConfirm(u) {
		return nil, ErrForbidden
	}
	s.store.RLock()
	defer s.store.RUnlock()
	words, err := s.store.LoadWords()
	if err != nil {
		return nil, err
	}
	out := []model.Word{}
	for _, w := range words {
		if w.PageID == pageID && w.Status == model.StatusPending {
			out = append(out, redactWord(w, u))
		}
	}
	return out, nil
}

// Failures 按权限返回失败记录（viewer 不可见）。
func (s *Service) Failures(u auth.User) ([]model.Failure, error) {
	if !auth.CanReadFailure(u) {
		return nil, ErrForbidden
	}
	s.store.RLock()
	defer s.store.RUnlock()
	failures, err := s.store.LoadFailures()
	if err != nil {
		return nil, err
	}
	return failures, nil
}

// AdvanceStage 逐阶段推进；要求当前页所有非失败词条已确认才能完成。
func (s *Service) AdvanceStage(u auth.User, pageID string) (*model.Page, error) {
	if !auth.CanConfirm(u) {
		return nil, ErrForbidden
	}
	s.store.Lock()
	defer s.store.Unlock()

	pages, err := s.store.LoadPages()
	if err != nil {
		return nil, err
	}
	page := findPage(pages, pageID)
	if page == nil {
		return nil, ErrNotFound
	}
	idx := model.StageIndex(page.Stage)
	if idx < 0 || idx >= len(model.Stages)-1 {
		return nil, ErrInvalidStage
	}
	words, err := s.store.LoadWords()
	if err != nil {
		return nil, err
	}
	next := model.Stages[idx+1]
	if next == model.StageCompleted {
		for _, w := range pageWords(words, pageID) {
			if w.Status != model.StatusConfirmed && w.Status != model.StatusFailed {
				return nil, errors.New("page has unresolved words before completion")
			}
		}
	}
	page.Stage = next
	page.UpdatedAt = s.now()
	if err := s.store.SavePages(pages); err != nil {
		return nil, err
	}
	if err := s.audit(u, "page.advance", pageID, map[string]string{"stage": string(next)}); err != nil {
		return nil, err
	}
	return page, nil
}

func redactPage(p model.Page, u auth.User) model.Page {
	if !auth.CanReadImage(u) {
		p.ImagePath = ""
	}
	return p
}

func redactWord(w model.Word, u auth.User) model.Word {
	if !auth.CanReadImage(u) {
		w.InkRegionPath = ""
	}
	return w
}
