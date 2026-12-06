package service_test

import (
	"context"
	"testing"

	"redaction-gateway/internal/domain"
	"redaction-gateway/internal/service"
)

func TestRedetectionPreservesManualAndReviewedBoundaries(t *testing.T) {
	t.Parallel()

	application, _ := newTestService(t)
	fixture := sensitiveFixture(t)
	caseRecord := ingestFixture(t, application, fixture, domain.PurposeModelTraining, adminActor)

	caseRecord, err := application.Detect(context.Background(), caseRecord.ID, adminActor)
	if err != nil {
		t.Fatalf("first detect: %v", err)
	}

	var personalRect domain.Rect
	var internalID string
	var adjustedInternal domain.Rect
	for _, region := range caseRecord.Regions {
		switch region.Kind {
		case domain.KindPersonalInfo:
			personalRect = region.Rect
		case domain.KindInternalID:
			internalID = region.ID
			adjustedInternal = region.Rect
			adjustedInternal.X += 10
			adjustedInternal.Y += 10
			adjustedInternal.Width -= 20
			adjustedInternal.Height -= 20
		}
	}
	if personalRect.Width == 0 || internalID == "" {
		t.Fatalf("detected regions missing: %#v", caseRecord.Regions)
	}

	manualRegion, _, err := application.AddManualRegion(caseRecord.ID, service.AddRegionInput{
		Actor: operatorActor,
		Kind:  domain.KindPersonalInfo,
		Rect:  personalRect,
		Label: "manual-ticket-001",
	})
	if err != nil {
		t.Fatalf("add manual region: %v", err)
	}

	caseRecord, err = application.ReviewBoundary(caseRecord.ID, internalID, reviewInput(adjustedInternal))
	if err != nil {
		t.Fatalf("review internal boundary: %v", err)
	}

	redetected, err := application.Detect(context.Background(), caseRecord.ID, operatorActor)
	if err != nil {
		t.Fatalf("redetect: %v", err)
	}

	var preservedManual *domain.Region
	var preservedReviewed *domain.Region
	for index := range redetected.Regions {
		region := redetected.Regions[index]
		if region.ID == manualRegion.ID {
			preservedManual = &redetected.Regions[index]
		}
		if region.ID == internalID {
			preservedReviewed = &redetected.Regions[index]
		}
	}
	if preservedManual == nil {
		t.Fatalf("manual region %s disappeared after redetection", manualRegion.ID)
	}
	if preservedManual.Rect != manualRegion.Rect || !preservedManual.Protected || preservedManual.Source != domain.SourceManual {
		t.Fatalf("manual region overwritten: %+v want %+v", preservedManual, manualRegion)
	}
	if preservedReviewed == nil {
		t.Fatalf("reviewed region %s disappeared after redetection", internalID)
	}
	if preservedReviewed.Rect != adjustedInternal || !preservedReviewed.Protected || preservedReviewed.Source != domain.SourceReviewed {
		t.Fatalf("reviewed boundary overwritten: %+v want rect %+v", preservedReviewed, adjustedInternal)
	}
	if len(redetected.Regions) != 4 {
		t.Fatalf("expected manual + reviewed + two fresh detector regions, got %d: %#v", len(redetected.Regions), redetected.Regions)
	}
}

func reviewInput(rect domain.Rect) service.ReviewRegionInput {
	return service.ReviewRegionInput{Actor: reviewerActor, Rect: &rect, Decision: "confirm", Note: "narrowed during boundary review"}
}
