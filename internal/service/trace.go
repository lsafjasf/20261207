package service

import (
	"deckflow/internal/domain"
)

// TraceEvidence 是溯源结果中的证据节点，携带段落原文与版本信息。
type TraceEvidence struct {
	EvidenceID    string `json:"evidence_id"`
	Alive         bool   `json:"alive"`
	Quote         string `json:"quote"`
	VersionID     string `json:"version_id"`
	VersionNo     int    `json:"version_no"`
	DocumentID    string `json:"document_id"`
	ParagraphID   string `json:"paragraph_id"`
	StableKey     string `json:"stable_key"`
	ParagraphText string `json:"paragraph_text"`
}

// TraceClaim 是溯源结果中的主张节点，含其支撑证据链与当前状态。
type TraceClaim struct {
	ClaimID      string         `json:"claim_id"`
	Text         string         `json:"text"`
	Status       string         `json:"status"`
	Reason       string         `json:"reason,omitempty"`
	BoundVersion string         `json:"bound_version"`
	Evidence     *TraceEvidence `json:"evidence,omitempty"`
}

// TraceResult 让整页主张都能回到原文。
type TraceResult struct {
	SlideID string       `json:"slide_id"`
	Claims  []TraceClaim `json:"claims"`
}

// TraceSlide 返回页面下每个主张到原文的完整链路。
func (s *Service) TraceSlide(c *Caller, slideID string) (*TraceResult, error) {
	if err := s.requireRole(c, domain.RoleViewer); err != nil {
		return nil, err
	}
	s.store.Lock()
	defer s.store.Unlock()

	slide, ok := s.store.S().Slides[slideID]
	if !ok {
		return nil, notFound("slide", slideID)
	}
	result := &TraceResult{SlideID: slide.ID, Claims: []TraceClaim{}}
	for _, claimID := range slide.ClaimIDs {
		claim, ok := s.store.S().Claims[claimID]
		if !ok {
			continue
		}
		result.Claims = append(result.Claims, s.buildTraceClaim(claim))
	}
	return result, nil
}

// buildTraceClaim 组装单个主张的溯源链，证据删除后仍保留历史指向。
func (s *Service) buildTraceClaim(claim *domain.Claim) TraceClaim {
	tc := TraceClaim{
		ClaimID:      claim.ID,
		Text:         claim.Text,
		Status:       string(claim.Status),
		Reason:       claim.Reason,
		BoundVersion: claim.BoundVersion,
	}
	ev, ok := s.store.S().Evidence[claim.EvidenceID]
	if !ok {
		return tc
	}
	te := &TraceEvidence{
		EvidenceID:  ev.ID,
		Alive:       ev.Alive,
		Quote:       ev.Quote,
		VersionID:   ev.VersionID,
		ParagraphID: ev.ParagraphID,
	}
	if version, ok := s.store.S().Versions[ev.VersionID]; ok {
		te.VersionNo = version.Version
		te.DocumentID = version.DocumentID
	}
	if p, ok := s.store.S().Paragraphs[ev.ParagraphID]; ok {
		te.StableKey = p.StableKey
		te.ParagraphText = p.Text
	}
	tc.Evidence = te
	return tc
}
