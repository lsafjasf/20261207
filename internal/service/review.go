package service

import (
	"fmt"
	"strings"

	"redaction-gateway/internal/domain"
)

type AddRegionInput struct {
	Actor domain.Actor
	Kind  domain.MaskKind
	Rect  domain.Rect
	Label string
}

type ReviewRegionInput struct {
	Actor    domain.Actor
	Rect     *domain.Rect
	Decision string
	Note     string
}

func (s *Service) AddManualRegion(caseID string, input AddRegionInput) (*domain.Region, *domain.Case, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := input.Actor.Authorize(domain.PermRegionWrite); err != nil {
		return nil, nil, err
	}
	caseRecord, err := s.store.GetCase(caseID)
	if err != nil {
		return nil, nil, err
	}
	if caseRecord.Status == domain.StatusRedacted || caseRecord.Status == domain.StatusModelCalled {
		return nil, nil, fmt.Errorf("%w: boundaries are locked after redaction", domain.ErrWorkflow)
	}
	originalData, err := s.store.ReadFile(caseRecord.OriginalPath)
	if err != nil {
		return nil, nil, fmt.Errorf("read original image: %w", err)
	}
	originalImage, _, err := decodeImage(originalData)
	if err != nil {
		return nil, nil, fmt.Errorf("decode original image: %w", err)
	}

	kind := input.Kind
	if kind == "" {
		kind = domain.KindPersonalInfo
	}
	if kind != domain.KindPersonalInfo && kind != domain.KindInternalID && kind != domain.KindManualMask {
		return nil, nil, fmt.Errorf("%w: unsupported mask kind %q", domain.ErrInvalidRequest, kind)
	}
	if err := input.Rect.Validate(originalImage.Bounds()); err != nil {
		return nil, nil, err
	}
	now := s.currentTime()
	region := domain.Region{
		ID:         s.newID("reg-manual"),
		Kind:       kind,
		Source:     domain.SourceManual,
		Rect:       input.Rect,
		Confidence: 1,
		Label:      defaultLabel(input.Label, "manual-boundary"),
		Protected:  true,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	caseRecord.Regions = append(caseRecord.Regions, region)
	caseRecord.Status = domain.StatusReviewing
	caseRecord.ReviewConfirmed = false
	s.addSnapshot(caseRecord, "add_manual_region", input.Actor,
		fmt.Sprintf("region=%s kind=%s rect=%s", region.ID, kind, formatRect(region.Rect)))
	if err := s.store.SaveCase(caseRecord); err != nil {
		return nil, nil, fmt.Errorf("persist manual region: %w", err)
	}
	return &region, caseRecord, nil
}

func (s *Service) ReviewBoundary(caseID, regionID string, input ReviewRegionInput) (*domain.Case, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := input.Actor.Authorize(domain.PermRegionReview); err != nil {
		return nil, err
	}
	caseRecord, err := s.store.GetCase(caseID)
	if err != nil {
		return nil, err
	}
	if caseRecord.Status == domain.StatusRedacted || caseRecord.Status == domain.StatusModelCalled {
		return nil, fmt.Errorf("%w: boundaries are locked after redaction", domain.ErrWorkflow)
	}
	index := -1
	for candidate := range caseRecord.Regions {
		if caseRecord.Regions[candidate].ID == regionID {
			index = candidate
			break
		}
	}
	if index < 0 {
		return nil, fmt.Errorf("%w: region %q", domain.ErrNotFound, regionID)
	}
	originalData, err := s.store.ReadFile(caseRecord.OriginalPath)
	if err != nil {
		return nil, fmt.Errorf("read original image: %w", err)
	}
	originalImage, _, err := decodeImage(originalData)
	if err != nil {
		return nil, fmt.Errorf("decode original image: %w", err)
	}

	decision := strings.ToLower(strings.TrimSpace(input.Decision))
	if decision == "" {
		decision = "confirm"
	}
	if decision != "confirm" && decision != "reject" {
		return nil, fmt.Errorf("%w: review decision must be confirm or reject", domain.ErrInvalidRequest)
	}

	if decision == "reject" {
		removed := caseRecord.Regions[index]
		caseRecord.Regions = append(caseRecord.Regions[:index], caseRecord.Regions[index+1:]...)
		caseRecord.Status = domain.StatusReviewing
		caseRecord.ReviewConfirmed = false
		s.addSnapshot(caseRecord, "reject_boundary", input.Actor,
			fmt.Sprintf("removed region=%s rect=%s note=%s", removed.ID, formatRect(removed.Rect), input.Note))
		return caseRecord, s.store.SaveCase(caseRecord)
	}

	region := caseRecord.Regions[index]
	if input.Rect != nil {
		if err := input.Rect.Validate(originalImage.Bounds()); err != nil {
			return nil, err
		}
		region.Rect = *input.Rect
	}
	now := s.currentTime()
	reviewedAt := now
	region.Source = domain.SourceReviewed
	region.Protected = true
	region.ReviewedBy = input.Actor.ID
	region.ReviewedAt = &reviewedAt
	region.UpdatedAt = now
	caseRecord.Regions[index] = region
	caseRecord.Status = domain.StatusReviewing
	caseRecord.ReviewConfirmed = false
	s.addSnapshot(caseRecord, "review_boundary", input.Actor,
		fmt.Sprintf("confirmed region=%s rect=%s note=%s", region.ID, formatRect(region.Rect), input.Note))
	if err := s.store.SaveCase(caseRecord); err != nil {
		return nil, fmt.Errorf("persist review: %w", err)
	}
	return caseRecord, nil
}

func (s *Service) ConfirmReview(caseID string, actor domain.Actor) (*domain.Case, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := actor.Authorize(domain.PermRegionReview); err != nil {
		return nil, err
	}
	caseRecord, err := s.store.GetCase(caseID)
	if err != nil {
		return nil, err
	}
	if len(caseRecord.Regions) == 0 {
		return nil, fmt.Errorf("%w: at least one boundary is required before confirmation", domain.ErrInvalidRequest)
	}
	caseRecord.ReviewConfirmed = true
	caseRecord.Status = domain.StatusReady
	s.addSnapshot(caseRecord, "confirm_review", actor,
		fmt.Sprintf("confirmed %d boundaries under policy %s", len(caseRecord.Regions), caseRecord.PolicyVersion))
	if err := s.store.SaveCase(caseRecord); err != nil {
		return nil, fmt.Errorf("persist review confirmation: %w", err)
	}
	return caseRecord, nil
}

func defaultLabel(label, fallback string) string {
	if strings.TrimSpace(label) == "" {
		return fallback
	}
	return label
}

func formatRect(rect domain.Rect) string {
	return fmt.Sprintf("(x=%d,y=%d,w=%d,h=%d)", rect.X, rect.Y, rect.Width, rect.Height)
}
