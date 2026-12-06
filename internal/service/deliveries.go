package service

import (
	"fmt"
	"path/filepath"

	"deckflow/internal/domain"
)

// Envelope 是所有 JSON 投递的统一信封，记录来源、处理状态与调用方。
type Envelope struct {
	Kind        string `json:"kind"`
	GeneratedAt string `json:"generated_at"`
	Caller      string `json:"caller"`
	Role        string `json:"role"`
	Count       int    `json:"count"`
	Payload     any    `json:"payload"`
}

// CitationRow 扁平化表达页面主张到证据版本的引用关系。
type CitationRow struct {
	SlideID       string `json:"slide_id"`
	SlideStatus   string `json:"slide_status"`
	ClaimID       string `json:"claim_id"`
	ClaimStatus   string `json:"claim_status"`
	EvidenceID    string `json:"evidence_id"`
	EvidenceAlive bool   `json:"evidence_alive"`
	VersionID     string `json:"version_id"`
	VersionNo     int    `json:"version_no"`
	DocumentID    string `json:"document_id"`
	ParagraphID   string `json:"paragraph_id"`
	StableKey     string `json:"stable_key"`
	Quote         string `json:"quote"`
}

// DeliverCitations 投递引用关系 JSON，至少需要 reviewer 权限。
func (s *Service) DeliverCitations(c *Caller) (*domain.DeliveryRecord, error) {
	if err := s.requireRole(c, domain.RoleReviewer); err != nil {
		return nil, err
	}
	if _, err := s.requireStage(domain.StageReview); err != nil {
		return nil, err
	}
	s.store.Lock()
	defer s.store.Unlock()

	rows := []CitationRow{}
	deck := s.ensureMainDeck()
	for _, slideID := range deck.SlideIDs {
		slide := s.store.S().Slides[slideID]
		for _, claimID := range slide.ClaimIDs {
			claim := s.store.S().Claims[claimID]
			row := CitationRow{
				SlideID:     slide.ID,
				SlideStatus: string(slide.Status),
				ClaimID:     claim.ID,
				ClaimStatus: string(claim.Status),
				EvidenceID:  claim.EvidenceID,
				VersionID:   claim.BoundVersion,
			}
			if ev, ok := s.store.S().Evidence[claim.EvidenceID]; ok {
				row.EvidenceAlive = ev.Alive
				row.ParagraphID = ev.ParagraphID
				row.Quote = ev.Quote
				if ver, ok := s.store.S().Versions[ev.VersionID]; ok {
					row.VersionNo = ver.Version
					row.DocumentID = ver.DocumentID
				}
				if p, ok := s.store.S().Paragraphs[ev.ParagraphID]; ok {
					row.StableKey = p.StableKey
				}
			}
			rows = append(rows, row)
		}
	}
	return s.writeDeliveryRecord(c, "citations", rows)
}

// DeliverRewrites 投递人工改写 JSON，至少需要 reviewer 权限。
func (s *Service) DeliverRewrites(c *Caller) (*domain.DeliveryRecord, error) {
	if err := s.requireRole(c, domain.RoleReviewer); err != nil {
		return nil, err
	}
	if _, err := s.requireStage(domain.StageReview); err != nil {
		return nil, err
	}
	s.store.Lock()
	defer s.store.Unlock()

	rows := []*domain.Rewrite{}
	for _, rw := range s.store.S().Rewrites {
		rows = append(rows, rw)
	}
	return s.writeDeliveryRecord(c, "rewrites", rows)
}

// SnapshotPayload 是发布快照内容，含完整演示稿与逐页溯源。
type SnapshotPayload struct {
	Deck   *domain.Deck    `json:"deck"`
	Slides []*domain.Slide `json:"slides"`
	Trace  []*TraceResult  `json:"trace"`
}

// DeliverSnapshot 发布快照，仅 admin 可执行，且所有页面必须确认且主张有效。
func (s *Service) DeliverSnapshot(c *Caller) (*domain.DeliveryRecord, error) {
	if err := s.requireRole(c, domain.RoleAdmin); err != nil {
		return nil, err
	}
	if _, err := s.requireStage(domain.StagePublish); err != nil {
		return nil, err
	}
	s.store.Lock()
	defer s.store.Unlock()

	deck := s.ensureMainDeck()
	for _, slideID := range deck.SlideIDs {
		slide := s.store.S().Slides[slideID]
		if slide.Status != domain.SlideConfirmed {
			return nil, unprocessable("snapshot_unconfirmed", "页面未确认，不能发布: "+slideID)
		}
		if bad := s.slideUnsupportedClaims(slide); len(bad) > 0 {
			return nil, unprocessable("snapshot_unsupported", "页面存在失效主张，不能发布: "+slideID)
		}
	}

	payload := &SnapshotPayload{Deck: deck, Slides: []*domain.Slide{}, Trace: []*TraceResult{}}
	for _, slideID := range deck.SlideIDs {
		slide := s.store.S().Slides[slideID]
		payload.Slides = append(payload.Slides, slide)
		trace := &TraceResult{SlideID: slide.ID, Claims: []TraceClaim{}}
		for _, claimID := range slide.ClaimIDs {
			trace.Claims = append(trace.Claims, s.buildTraceClaim(s.store.S().Claims[claimID]))
		}
		payload.Trace = append(payload.Trace, trace)
	}
	return s.writeDeliveryRecord(c, "snapshot", payload)
}

// writeDeliveryRecord 统一构建信封、写文件并登记投递记录。
func (s *Service) writeDeliveryRecord(c *Caller, kind string, payload any) (*domain.DeliveryRecord, error) {
	now := s.store.timeNow()
	filename := fmt.Sprintf("%s_%d.json", kind, now.UnixNano())
	envelope := Envelope{
		Kind:        kind,
		GeneratedAt: now.Format("2006-01-02T15:04:05.000000000Z07:00"),
		Caller:      c.Name,
		Role:        string(c.Role),
		Payload:     payload,
	}

	count := 0
	switch v := payload.(type) {
	case []CitationRow:
		count = len(v)
	case []*domain.Rewrite:
		count = len(v)
	case *SnapshotPayload:
		count = len(v.Slides)
	}
	envelope.Count = count

	full, err := s.store.writeDelivery(filename, envelope)
	if err != nil {
		return nil, err
	}
	rec := &domain.DeliveryRecord{
		ID:          s.store.nextID("dlv"),
		Kind:        kind,
		Path:        filepath.Base(full),
		Caller:      c.Name,
		Role:        c.Role,
		RecordCount: count,
		CreatedAt:   now,
	}
	s.store.S().Deliveries = append(s.store.S().Deliveries, rec)
	s.store.appendAudit("delivery."+kind, c.Name, c.Role, rec.Path, "count "+itoa(count))
	if err := s.store.persist(); err != nil {
		return nil, err
	}
	return rec, nil
}
