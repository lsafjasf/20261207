package service

import (
	"context"
	"fmt"

	"redaction-gateway/internal/domain"
	"redaction-gateway/internal/store"
)

func (s *Service) Redact(_ context.Context, caseID string, actor domain.Actor) (*domain.Case, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := actor.Authorize(domain.PermRedactRun); err != nil {
		return nil, err
	}
	caseRecord, err := s.store.GetCase(caseID)
	if err != nil {
		return nil, err
	}
	if caseRecord.Status == domain.StatusCreated {
		return nil, fmt.Errorf("%w: run detection or add a boundary before redaction", domain.ErrWorkflow)
	}
	if !caseRecord.ReviewConfirmed {
		return nil, fmt.Errorf("%w: boundary review must be confirmed before redaction", domain.ErrWorkflow)
	}

	policySnapshot, err := s.store.GetPolicy(caseRecord.PolicyVersion)
	if err != nil {
		return nil, err
	}
	config := policySnapshot.Purposes[caseRecord.Purpose]
	missing := missingRequiredKinds(caseRecord.Regions, config.RequiredKinds, config.MinConfidence)
	if len(missing) > 0 {
		cause := fmt.Errorf("policy %s purpose %s requires masked regions for %v",
			policySnapshot.Version, caseRecord.Purpose, missing)
		return s.failRedaction(caseRecord, actor, cause)
	}

	originalData, err := s.store.ReadFile(caseRecord.OriginalPath)
	if err != nil {
		return s.failRedaction(caseRecord, actor, fmt.Errorf("read original image: %w", err))
	}
	originalImage, _, err := decodeImage(originalData)
	if err != nil {
		return s.failRedaction(caseRecord, actor, fmt.Errorf("decode original image: %w", err))
	}
	result, err := s.redact(originalImage, caseRecord.Regions)
	if err != nil {
		return s.failRedaction(caseRecord, actor, fmt.Errorf("redaction engine failed: %w", err))
	}

	now := s.currentTime()
	manifest := &domain.RedactionManifest{
		ID:            s.newID("man"),
		CaseID:        caseRecord.ID,
		PolicyVersion: caseRecord.PolicyVersion,
		Purpose:       caseRecord.Purpose,
		Algorithm:     config.Algorithm,
		Regions:       cloneRegions(caseRecord.Regions),
		SourceSHA256:  caseRecord.OriginalSHA256,
		SafeSHA256:    store.SHA256Hex(result.PNG),
		CreatedAt:     now,
	}
	imagePath, _, err := s.store.SaveRedactionArtifact(manifest, result.PNG)
	if err != nil {
		return s.failRedaction(caseRecord, actor, fmt.Errorf("store redacted artifact: %w", err))
	}
	manifest.SafePath = imagePath

	caseRecord.Redaction = &domain.RedactionState{
		Success:     true,
		Manifest:    manifest,
		AttemptedAt: now,
	}
	caseRecord.Status = domain.StatusRedacted
	s.addSnapshot(caseRecord, "redact", actor,
		fmt.Sprintf("manifest=%s policy=%s regions=%d safe_sha256=%s",
			manifest.ID, manifest.PolicyVersion, len(manifest.Regions), manifest.SafeSHA256))
	if err := s.store.SaveCase(caseRecord); err != nil {
		return nil, fmt.Errorf("persist successful redaction: %w", err)
	}
	receipt := domain.Receipt{
		Type:          "redaction_completed",
		CaseID:        caseRecord.ID,
		ImageID:       caseRecord.ImageID,
		Operator:      actor,
		Action:        "redact_image",
		Decision:      "delivered",
		PolicyVersion: manifest.PolicyVersion,
		Detail:        fmt.Sprintf("manifest=%s regions=%d", manifest.ID, len(manifest.Regions)),
		Checksum:      manifest.SafeSHA256,
	}
	if err := s.deliverReceipt(receipt); err != nil {
		return caseRecord, err
	}
	return caseRecord, nil
}

func missingRequiredKinds(regions []domain.Region, required []domain.MaskKind, minConfidence float64) []domain.MaskKind {
	present := make(map[domain.MaskKind]bool)
	for _, region := range regions {
		if region.Confidence < minConfidence {
			continue
		}
		present[region.Kind] = true
	}
	missing := make([]domain.MaskKind, 0)
	for _, kind := range required {
		if !present[kind] {
			missing = append(missing, kind)
		}
	}
	return missing
}

func (s *Service) failRedaction(caseRecord *domain.Case, actor domain.Actor, cause error) (*domain.Case, error) {
	now := s.currentTime()
	caseRecord.Redaction = &domain.RedactionState{
		Success:     false,
		Error:       cause.Error(),
		AttemptedAt: now,
	}
	caseRecord.Status = domain.StatusBlocked
	s.addSnapshot(caseRecord, "redaction_failed", actor, cause.Error())
	if err := s.store.SaveCase(caseRecord); err != nil {
		return caseRecord, fmt.Errorf("persist blocked redaction: %w", err)
	}
	receipt := domain.Receipt{
		Type:          "redaction_failed",
		CaseID:        caseRecord.ID,
		ImageID:       caseRecord.ImageID,
		Operator:      actor,
		Action:        "redact_image",
		Decision:      "blocked",
		PolicyVersion: caseRecord.PolicyVersion,
		Detail:        cause.Error(),
	}
	if err := s.deliverReceipt(receipt); err != nil {
		return caseRecord, err
	}
	return caseRecord, fmt.Errorf("%w: %v", domain.ErrRedactionBlocked, cause)
}
