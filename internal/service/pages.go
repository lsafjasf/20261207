package service

import (
	"errors"
	"fmt"

	"notescribe/internal/auth"
	"notescribe/internal/model"
	"notescribe/internal/recognize"
)

// SeedMock 写入潦草与混写样本；已存在的页面不重建，只补缺失词条。
func (s *Service) SeedMock(u auth.User) ([]model.Page, error) {
	s.store.Lock()
	defer s.store.Unlock()

	pages, err := s.store.LoadPages()
	if err != nil {
		return nil, err
	}
	words, err := s.store.LoadWords()
	if err != nil {
		return nil, err
	}
	failures, err := s.store.LoadFailures()
	if err != nil {
		return nil, err
	}

	created := []model.Page{}
	for _, sample := range recognize.Samples() {
		pageID := "page-" + sample.Kind
		idx := pageIndex(pages, pageID)
		if idx < 0 {
			imagePath, imgErr := recognize.WritePageImage(s.store.Dir(), pageID, sample.Width, sample.Height, int(sample.PageNumber)*97)
			if imgErr != nil {
				return nil, imgErr
			}
			now := s.now()
			p := model.Page{
				ID: pageID, NotebookID: "nb-mock", PageNumber: sample.PageNumber,
				Title: sample.Title, ImagePath: imagePath, Stage: model.StageIngest,
				RecognitionVer: 0, SampleKind: sample.Kind, Source: recognize.SourceMock,
				CreatedAt: now, UpdatedAt: now,
			}
			pages = append(pages, p)
			idx = len(pages) - 1
			created = append(created, p)
		}
		page := &pages[idx]

		existing := pageWords(words, pageID)
		version := page.RecognitionVer + 1
		res := s.engine.Recognize(*page, sample, existing, version)
		for i := range res.Words {
			w := &res.Words[i]
			if hasWordID(words, w.ID) {
				continue
			}
			inkPath, inkErr := s.engine.WriteInk(s.store.Dir(), pageID, *w, sample.PageNumber*131+w.Order)
			if inkErr != nil {
				return nil, inkErr
			}
			w.InkRegionPath = inkPath
			words = append(words, *w)
		}
		failures = append(failures, res.Failures...)
		page.RecognitionVer = version
		page.UpdatedAt = s.now()
	}

	if err := s.store.SavePages(pages); err != nil {
		return nil, err
	}
	if err := s.store.SaveWords(words); err != nil {
		return nil, err
	}
	if err := s.store.SaveFailures(mergeFailures(failures)); err != nil {
		return nil, err
	}
	if err := s.auditLocked(u, "seed.mock", "pages", map[string]int{"created": len(created)}); err != nil {
		return nil, err
	}
	return created, nil
}

// Rerun 对单页重新识别：已确认词条原样保留，只更新未确认部分。
func (s *Service) Rerun(u auth.User, pageID string) (*model.Page, error) {
	if !auth.CanAnnotate(u) {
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
		return nil, errors.Join(ErrNotFound, errors.New("page"))
	}
	sample, ok := sampleByKind(page.SampleKind)
	if !ok {
		return nil, fmt.Errorf("sample %s not found", page.SampleKind)
	}
	words, err := s.store.LoadWords()
	if err != nil {
		return nil, err
	}
	version := page.RecognitionVer + 1
	res := s.engine.Recognize(*page, sample, pageWords(words, pageID), version)

	kept := []model.Word{}
	for _, w := range words {
		if w.PageID == pageID && w.Status == model.StatusConfirmed {
			kept = append(kept, w)
		} else if w.PageID != pageID {
			kept = append(kept, w)
		}
	}
	for i := range res.Words {
		w := &res.Words[i]
		inkPath, inkErr := s.engine.WriteInk(s.store.Dir(), pageID, *w, sample.PageNumber*131+w.Order)
		if inkErr != nil {
			return nil, inkErr
		}
		w.InkRegionPath = inkPath
		kept = append(kept, *w)
	}
	if err := s.store.SaveWords(kept); err != nil {
		return nil, err
	}
	failures, err := s.store.LoadFailures()
	if err != nil {
		return nil, err
	}
	failures = append(failures, res.Failures...)
	if err := s.store.SaveFailures(mergeFailures(failures)); err != nil {
		return nil, err
	}
	page.RecognitionVer = version
	page.Stage = model.StageReview
	page.UpdatedAt = s.now()
	if err := s.store.SavePages(pages); err != nil {
		return nil, err
	}
	if err := s.auditLocked(u, "recognize.rerun", pageID, version); err != nil {
		return nil, err
	}
	return page, nil
}

func (s *Service) auditLocked(u auth.User, action, resource string, detail interface{}) error {
	return s.audit(u, action, resource, detail)
}

func pageWords(words []model.Word, pageID string) []model.Word {
	out := []model.Word{}
	for _, w := range words {
		if w.PageID == pageID {
			out = append(out, w)
		}
	}
	return out
}

func hasWordID(words []model.Word, id string) bool {
	for _, w := range words {
		if w.ID == id {
			return true
		}
	}
	return false
}

func mergeFailures(in []model.Failure) []model.Failure {
	seen := map[string]bool{}
	out := []model.Failure{}
	for _, f := range in {
		if seen[f.ID] {
			continue
		}
		seen[f.ID] = true
		out = append(out, f)
	}
	return out
}

func sampleByKind(kind string) (recognize.Sample, bool) {
	for _, sm := range recognize.Samples() {
		if sm.Kind == kind {
			return sm, true
		}
	}
	return recognize.Sample{}, false
}
