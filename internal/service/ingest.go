package service

import (
	"context"
	"fmt"
	"image"
	"sort"

	"redaction-gateway/internal/domain"
)

type IngestInput struct {
	Actor    domain.Actor
	Purpose  domain.Purpose
	Data     []byte
	Filename string
}

func (s *Service) Ingest(_ context.Context, input IngestInput) (*domain.Case, error) {
	if err := input.Actor.Authorize(domain.PermCaseCreate); err != nil {
		return nil, err
	}
	if len(input.Data) == 0 {
		return nil, fmt.Errorf("%w: image data is empty", domain.ErrInvalidRequest)
	}
	purpose := input.Purpose
	if purpose == "" {
		purpose = domain.PurposeModelInference
	}
	activePolicy := s.store.ActivePolicy()
	_, ok := activePolicy.Purposes[purpose]
	if !ok {
		return nil, fmt.Errorf("%w: purpose %q is not configured by active policy %q",
			domain.ErrInvalidRequest, purpose, activePolicy.Version)
	}

	decoded, format, err := decodeImage(input.Data)
	if err != nil {
		return nil, fmt.Errorf("decode image %q: %w", input.Filename, err)
	}
	bounds := decoded.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return nil, fmt.Errorf("%w: image has empty dimensions", domain.ErrInvalidRequest)
	}

	caseID := s.newID("case")
	originalPath, checksum, err := s.store.SaveOriginal(caseID, format, input.Data)
	if err != nil {
		return nil, fmt.Errorf("store original image: %w", err)
	}
	now := s.currentTime()
	caseRecord := &domain.Case{
		ID:               caseID,
		ImageID:          "img-" + checksum[:16],
		OriginalPath:     originalPath,
		OriginalSHA256:   checksum,
		Purpose:          purpose,
		PolicyVersion:    activePolicy.Version,
		Status:           domain.StatusCreated,
		Regions:          []domain.Region{},
		ModelCalls:       []domain.ModelCall{},
		OriginalAccesses: []domain.OriginalAccess{},
		History:          []domain.Snapshot{},
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	s.addSnapshot(caseRecord, "ingest", input.Actor,
		fmt.Sprintf("format=%s dimensions=%dx%d policy=%s", format, bounds.Dx(), bounds.Dy(), activePolicy.Version))
	if err := s.store.SaveCase(caseRecord); err != nil {
		return nil, fmt.Errorf("persist case: %w", err)
	}
	return caseRecord, nil
}

func (s *Service) Detect(ctx context.Context, caseID string, actor domain.Actor) (*domain.Case, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := actor.Authorize(domain.PermDetectRun); err != nil {
		return nil, err
	}
	caseRecord, err := s.store.GetCase(caseID)
	if err != nil {
		return nil, err
	}
	if caseRecord.Status == domain.StatusRedacted || caseRecord.Status == domain.StatusModelCalled {
		return nil, fmt.Errorf("%w: detection is closed after successful redaction", domain.ErrWorkflow)
	}
	policySnapshot, err := s.store.GetPolicy(caseRecord.PolicyVersion)
	if err != nil {
		return nil, err
	}
	config := policySnapshot.Purposes[caseRecord.Purpose]
	originalData, err := s.store.ReadFile(caseRecord.OriginalPath)
	if err != nil {
		return nil, fmt.Errorf("read original image: %w", err)
	}
	originalImage, _, err := decodeImage(originalData)
	if err != nil {
		return nil, fmt.Errorf("decode original image: %w", err)
	}
	proposals, err := s.detector.Detect(ctx, originalImage, caseRecord.Purpose, config)
	if err != nil {
		return nil, fmt.Errorf("local mock detection failed: %w", err)
	}

	merged := make([]domain.Region, 0, len(caseRecord.Regions)+len(proposals))
	protectedCount := 0
	for _, existing := range caseRecord.Regions {
		if existing.Source == domain.SourceManual || existing.Source == domain.SourceReviewed || existing.Protected {
			merged = append(merged, existing)
			protectedCount++
		}
	}
	now := s.currentTime()
	for _, proposal := range proposals {
		rect := expandRect(proposal.Rect, config.Padding, originalImage.Bounds())
		merged = append(merged, domain.Region{
			ID:         s.newID("reg"),
			Kind:       proposal.Kind,
			Source:     domain.SourceDetector,
			Rect:       rect,
			Confidence: proposal.Confidence,
			Label:      proposal.Label,
			Protected:  false,
			CreatedAt:  now,
			UpdatedAt:  now,
		})
	}
	sortRegions(merged)

	caseRecord.Regions = merged
	caseRecord.Status = domain.StatusDetected
	caseRecord.ReviewConfirmed = false
	s.addSnapshot(caseRecord, "detect", actor,
		fmt.Sprintf("detector returned %d regions; preserved %d manual/reviewed regions", len(proposals), protectedCount))
	if err := s.store.SaveCase(caseRecord); err != nil {
		return nil, fmt.Errorf("persist detection: %w", err)
	}
	return caseRecord, nil
}

func expandRect(rect domain.Rect, padding int, bounds image.Rectangle) domain.Rect {
	if padding <= 0 {
		return rect
	}
	minX := bounds.Min.X
	minY := bounds.Min.Y
	maxX := bounds.Max.X
	maxY := bounds.Max.Y
	x := rect.X - padding
	y := rect.Y - padding
	right := rect.X + rect.Width + padding
	bottom := rect.Y + rect.Height + padding
	if x < minX {
		x = minX
	}
	if y < minY {
		y = minY
	}
	if right > maxX {
		right = maxX
	}
	if bottom > maxY {
		bottom = maxY
	}
	return domain.Rect{X: x, Y: y, Width: right - x, Height: bottom - y}
}

func sortRegions(regions []domain.Region) {
	sort.SliceStable(regions, func(i, j int) bool {
		left, right := regions[i], regions[j]
		if left.Kind != right.Kind {
			return left.Kind < right.Kind
		}
		if left.Rect.Y != right.Rect.Y {
			return left.Rect.Y < right.Rect.Y
		}
		if left.Rect.X != right.Rect.X {
			return left.Rect.X < right.Rect.X
		}
		return left.ID < right.ID
	})
}
