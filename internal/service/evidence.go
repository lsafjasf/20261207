package service

import (
	"deckflow/internal/domain"
)

type CreateEvidenceRequest struct {
	VersionID   string `json:"version_id"`
	ParagraphID string `json:"paragraph_id"`
	Quote       string `json:"quote"`
	Note        string `json:"note"`
}

// CreateEvidence 绑定具体文档版本与段落，生成可被主张引用的证据。
func (s *Service) CreateEvidence(c *Caller, req CreateEvidenceRequest) (*domain.Evidence, error) {
	if err := s.requireRole(c, domain.RoleEditor); err != nil {
		return nil, err
	}
	if _, err := s.requireStage(domain.StageEvidence); err != nil {
		return nil, err
	}
	if req.VersionID == "" || req.ParagraphID == "" || req.Quote == "" {
		return nil, badRequest("invalid_evidence", "version_id, paragraph_id and quote are required")
	}
	s.store.Lock()
	defer s.store.Unlock()

	version, ok := s.store.S().Versions[req.VersionID]
	if !ok {
		return nil, notFound("version", req.VersionID)
	}
	paragraph, ok := s.store.S().Paragraphs[req.ParagraphID]
	if !ok || paragraph.VersionID != version.ID {
		return nil, badRequest("paragraph_mismatch", "paragraph does not belong to the given version")
	}
	ev := &domain.Evidence{
		ID:          s.store.nextID("evi"),
		VersionID:   version.ID,
		ParagraphID: paragraph.ID,
		Quote:       req.Quote,
		Note:        req.Note,
		Alive:       true,
		CreatedBy:   c.Name,
		CreatedAt:   s.store.timeNow(),
	}
	s.store.S().Evidence[ev.ID] = ev
	s.store.appendAudit("evidence.create", c.Name, c.Role, ev.ID, paragraph.StableKey)
	if err := s.store.persist(); err != nil {
		return nil, err
	}
	return ev, nil
}

// DeleteEvidence 软删除证据，并让失去支撑的主张立即失效。
func (s *Service) DeleteEvidence(c *Caller, evidenceID string) (*domain.Evidence, error) {
	if err := s.requireRole(c, domain.RoleEditor); err != nil {
		return nil, err
	}
	if _, err := s.requireMinStage(domain.StageEvidence); err != nil {
		return nil, err
	}
	s.store.Lock()
	defer s.store.Unlock()

	ev, ok := s.store.S().Evidence[evidenceID]
	if !ok {
		return nil, notFound("evidence", evidenceID)
	}
	if !ev.Alive {
		return nil, conflict("evidence_deleted", "evidence already deleted")
	}
	if c.Role != domain.RoleAdmin && ev.CreatedBy != c.Name {
		return nil, forbidden("delete evidence created by another caller")
	}
	now := s.store.timeNow()
	ev.Alive = false
	ev.DeletedBy = c.Name
	ev.DeletedAt = now

	affected := s.invalidateClaimsForEvidence(ev.ID, "evidence deleted: "+ev.ID)
	s.store.appendAudit("evidence.delete", c.Name, c.Role, ev.ID,
		"claims invalidated: "+itoa(len(affected)))
	if err := s.store.persist(); err != nil {
		return nil, err
	}
	return ev, nil
}

// invalidateClaimsForEvidence 把引用该证据的主张全部置为 unsupported，返回受影响 ID。
func (s *Service) invalidateClaimsForEvidence(evidenceID, reason string) []string {
	now := s.store.timeNow()
	affected := []string{}
	for _, claim := range s.store.S().Claims {
		if claim.EvidenceID == evidenceID && claim.Status == domain.ClaimSupported {
			claim.Status = domain.ClaimUnsupported
			claim.Reason = reason
			claim.UpdatedAt = now
			affected = append(affected, claim.ID)
		}
	}
	return affected
}
