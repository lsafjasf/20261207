package service

import (
	"errors"

	"notescribe/internal/auth"
	"notescribe/internal/model"
)

// ConfirmWord 逐词确认候选；确认后保留原始笔迹区域，后续批注不可覆盖。
func (s *Service) ConfirmWord(u auth.User, wordID, candidateValue string) (*model.Word, error) {
	if !auth.CanConfirm(u) {
		return nil, ErrForbidden
	}
	s.store.Lock()
	defer s.store.Unlock()

	words, err := s.store.LoadWords()
	if err != nil {
		return nil, err
	}
	w := findWord(words, wordID)
	if w == nil {
		return nil, ErrNotFound
	}
	if w.Status == model.StatusConfirmed {
		return nil, ErrAlreadyConfirmed
	}
	if !candidateAllowed(*w, candidateValue) {
		return nil, ErrInvalidCandidate
	}
	now := s.now()
	w.Selected = candidateValue
	w.Status = model.StatusConfirmed
	w.ConfirmedBy = u.ID
	w.ConfirmedAt = &now
	w.UpdatedAt = now
	if err := s.store.SaveWords(words); err != nil {
		return nil, err
	}
	if err := s.audit(u, "word.confirm", wordID, map[string]string{"value": candidateValue}); err != nil {
		return nil, err
	}
	return w, nil
}

// Annotate 回写批注；已确认内容受保护，只允许更新未确认词条。
func (s *Service) Annotate(u auth.User, wordID, annotation string) (*model.Word, error) {
	if !auth.CanAnnotate(u) {
		return nil, ErrForbidden
	}
	s.store.Lock()
	defer s.store.Unlock()

	words, err := s.store.LoadWords()
	if err != nil {
		return nil, err
	}
	w := findWord(words, wordID)
	if w == nil {
		return nil, ErrNotFound
	}
	if w.Status == model.StatusConfirmed {
		return nil, ErrAlreadyConfirmed
	}
	w.Annotation = annotation
	w.AnnotatedBy = u.ID
	w.UpdatedAt = s.now()
	if err := s.store.SaveWords(words); err != nil {
		return nil, err
	}
	if err := s.audit(u, "word.annotate", wordID, nil); err != nil {
		return nil, err
	}
	return w, nil
}

// AddManualWord 把人工词写入独立 JSON 文件，同时只向页面补一条相关词条。
func (s *Service) AddManualWord(u auth.User, pageID, value string, box model.BBox) (*model.ManualWord, error) {
	if !auth.CanAnnotate(u) {
		return nil, ErrForbidden
	}
	s.store.Lock()
	defer s.store.Unlock()

	pages, err := s.store.LoadPages()
	if err != nil {
		return nil, err
	}
	if findPage(pages, pageID) == nil {
		return nil, ErrNotFound
	}
	manual, err := s.store.LoadManualWords()
	if err != nil {
		return nil, err
	}
	mw := model.ManualWord{
		ID: s.newID("mw"), PageID: pageID, Value: value, BBox: box,
		CreatedBy: u.ID, Source: "manual-entry", CreatedAt: s.now(),
	}
	manual = append(manual, mw)
	if err := s.store.SaveManualWords(manual); err != nil {
		return nil, err
	}

	words, err := s.store.LoadWords()
	if err != nil {
		return nil, err
	}
	now := s.now()
	word := model.Word{
		ID: s.newID("w"), PageID: pageID, Order: len(pageWords(words, pageID)),
		Token: value, BBox: box, Manual: true, ManualBy: u.ID,
		Candidates: []model.Candidate{{Value: value, Confidence: 1, Source: "manual-entry"}},
		Selected:   value, Status: model.StatusPending, Stage: 1,
		RecognitionVer: currentVersion(pages, pageID), Source: "manual-entry",
		CreatedAt: now, UpdatedAt: now,
	}
	words = append(words, word)
	if err := s.store.SaveWords(words); err != nil {
		return nil, err
	}
	if err := s.audit(u, "manual-word.add", pageID, map[string]string{"value": value}); err != nil {
		return nil, err
	}
	return &mw, nil
}

// HandleFailure 标记失败记录的处理状态，保留原始来源与版本。
func (s *Service) HandleFailure(u auth.User, failureID, status string) (*model.Failure, error) {
	if !auth.CanAnnotate(u) {
		return nil, ErrForbidden
	}
	s.store.Lock()
	defer s.store.Unlock()

	failures, err := s.store.LoadFailures()
	if err != nil {
		return nil, err
	}
	for i := range failures {
		if failures[i].ID != failureID {
			continue
		}
		now := s.now()
		failures[i].Status = status
		failures[i].HandledBy = u.ID
		failures[i].HandledAt = &now
		if err := s.store.SaveFailures(failures); err != nil {
			return nil, err
		}
		if err := s.audit(u, "failure.handle", failureID, map[string]string{"status": status}); err != nil {
			return nil, err
		}
		return &failures[i], nil
	}
	return nil, errors.Join(ErrNotFound, errors.New("failure"))
}

func candidateAllowed(w model.Word, value string) bool {
	for _, c := range w.Candidates {
		if c.Value == value {
			return true
		}
	}
	return false
}

func currentVersion(pages []model.Page, pageID string) int {
	if p := findPage(pages, pageID); p != nil {
		return p.RecognitionVer
	}
	return 0
}
