package service

import (
	"crypto/sha256"
	"encoding/hex"
	"time"

	"deckflow/internal/domain"
)

type IngestRequest struct {
	Title      string           `json:"title"`
	Paragraphs []ParagraphInput `json:"paragraphs"`
}

type ParagraphInput struct {
	StableKey string `json:"stable_key"`
	Text      string `json:"text"`
}

type ReopenImpact struct {
	DocumentID     string   `json:"document_id"`
	NewVersion     int      `json:"new_version"`
	ChangedKeys    []string `json:"changed_keys"`
	ReopenedSlides []string `json:"reopened_slides"`
}

// IngestDocument 创建研究材料及其首个不可变版本与段落集合。
func (s *Service) IngestDocument(c *Caller, req IngestRequest) (*domain.Document, error) {
	if err := s.requireRole(c, domain.RoleEditor); err != nil {
		return nil, err
	}
	if _, err := s.requireStage(domain.StageIngest); err != nil {
		return nil, err
	}
	if req.Title == "" || len(req.Paragraphs) == 0 {
		return nil, badRequest("invalid_document", "title and at least one paragraph are required")
	}
	s.store.Lock()
	defer s.store.Unlock()

	now := s.store.timeNow()
	doc := &domain.Document{
		ID:             s.store.nextID("doc"),
		Title:          req.Title,
		CurrentVersion: 1,
		VersionIDs:     []string{},
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	s.store.S().Documents[doc.ID] = doc
	s.createVersion(doc, req.Paragraphs, now)
	s.store.appendAudit("document.ingest", c.Name, c.Role, doc.ID, req.Title)
	if err := s.store.persist(); err != nil {
		return nil, err
	}
	return doc, nil
}

// createVersion 持久化一个文档版本及其段落，并把版本挂到文档上。
func (s *Service) createVersion(doc *domain.Document, paras []ParagraphInput, now time.Time) *domain.DocumentVersion {
	version := s.buildVersion(doc, doc.CurrentVersion, paras, now)
	doc.VersionIDs = append(doc.VersionIDs, version.ID)
	return version
}

// buildVersion 创建版本记录与该版本下的全部段落。
func (s *Service) buildVersion(doc *domain.Document, no int, paras []ParagraphInput, now time.Time) *domain.DocumentVersion {
	version := &domain.DocumentVersion{
		ID:           s.store.nextID("ver"),
		DocumentID:   doc.ID,
		Version:      no,
		SourceHash:   hashParagraphs(paras),
		ParagraphIDs: []string{},
		CreatedAt:    now,
	}
	s.store.S().Versions[version.ID] = version
	for i, in := range paras {
		p := &domain.Paragraph{
			ID:        s.store.nextID("par"),
			VersionID: version.ID,
			StableKey: in.StableKey,
			Ordinal:   i,
			Text:      in.Text,
		}
		s.store.S().Paragraphs[p.ID] = p
		version.ParagraphIDs = append(version.ParagraphIDs, p.ID)
	}
	return version
}

// UpdateDocument 写入材料新版本，仅重开引用了变化段落的页面。
func (s *Service) UpdateDocument(c *Caller, docID string, paras []ParagraphInput) (*ReopenImpact, error) {
	if err := s.requireRole(c, domain.RoleEditor); err != nil {
		return nil, err
	}
	if _, err := s.requireMinStage(domain.StageIngest); err != nil {
		return nil, err
	}
	if len(paras) == 0 {
		return nil, badRequest("invalid_document", "at least one paragraph is required")
	}
	s.store.Lock()
	defer s.store.Unlock()

	doc, ok := s.store.S().Documents[docID]
	if !ok {
		return nil, notFound("document", docID)
	}
	changed := s.diffParagraphs(doc, paras)
	now := s.store.timeNow()
	doc.CurrentVersion++
	doc.UpdatedAt = now
	version := s.buildVersion(doc, doc.CurrentVersion, paras, now)
	doc.VersionIDs = append(doc.VersionIDs, version.ID)

	reopened := s.reopenByKeys(version.ID, changed, now)
	impact := &ReopenImpact{
		DocumentID:     doc.ID,
		NewVersion:     doc.CurrentVersion,
		ChangedKeys:    changed,
		ReopenedSlides: reopened,
	}
	s.store.appendAudit("document.update", c.Name, c.Role, doc.ID,
		"version "+itoa(doc.CurrentVersion)+", reopened "+itoa(len(reopened)))
	if err := s.store.persist(); err != nil {
		return nil, err
	}
	return impact, nil
}

// diffParagraphs 对比最新版本段落，返回内容变化或缺失的 stable key。
func (s *Service) diffParagraphs(doc *domain.Document, paras []ParagraphInput) []string {
	latestID := doc.VersionIDs[len(doc.VersionIDs)-1]
	oldByKey := map[string]string{}
	for _, pid := range s.store.S().Versions[latestID].ParagraphIDs {
		p := s.store.S().Paragraphs[pid]
		oldByKey[p.StableKey] = p.Text
	}
	changed := []string{}
	seen := map[string]bool{}
	for _, in := range paras {
		seen[in.StableKey] = true
		if old, ok := oldByKey[in.StableKey]; !ok || old != in.Text {
			changed = append(changed, in.StableKey)
		}
	}
	for key := range oldByKey {
		if !seen[key] {
			changed = append(changed, key)
		}
	}
	return changed
}

// reopenByKeys 将经 主张→证据→段落 链命中变化段落的已确认页面标记为 reopened。
func (s *Service) reopenByKeys(versionID string, changedKeys []string, now time.Time) []string {
	changed := map[string]bool{}
	for _, key := range changedKeys {
		changed[key] = true
	}
	version := s.store.S().Versions[versionID]
	reopened := []string{}
	for _, slide := range s.store.S().Slides {
		if slide.Status != domain.SlideConfirmed {
			continue
		}
		if !s.slideTouchesKeys(slide, version.DocumentID, changed) {
			continue
		}
		slide.Status = domain.SlideReopened
		slide.UpdatedAt = now
		reopened = append(reopened, slide.ID)
	}
	return reopened
}

// slideTouchesKeys 判断页面是否有有效主张经由证据命中了变化段落。
func (s *Service) slideTouchesKeys(slide *domain.Slide, docID string, changed map[string]bool) bool {
	for _, claimID := range slide.ClaimIDs {
		claim, ok := s.store.S().Claims[claimID]
		if !ok {
			continue
		}
		ev, ok := s.store.S().Evidence[claim.EvidenceID]
		if !ok || !ev.Alive {
			continue
		}
		ver, ok := s.store.S().Versions[ev.VersionID]
		if !ok || ver.DocumentID != docID {
			continue
		}
		if p, ok := s.store.S().Paragraphs[ev.ParagraphID]; ok && changed[p.StableKey] {
			return true
		}
	}
	return false
}

func hashParagraphs(paras []ParagraphInput) string {
	h := sha256.New()
	for _, p := range paras {
		h.Write([]byte(p.StableKey))
		h.Write([]byte{0})
		h.Write([]byte(p.Text))
		h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
