package detect_test

import (
	"bytes"
	"context"
	"image/png"
	"testing"

	"redaction-gateway/internal/detect"
	"redaction-gateway/internal/domain"
	"redaction-gateway/internal/imaging"
	"redaction-gateway/internal/policy"
)

func TestMockDetectorFindsPersonalAndInternalMarkers(t *testing.T) {
	t.Parallel()

	fixture, err := imaging.NewSensitiveFixturePNG()
	if err != nil {
		t.Fatalf("create fixture: %v", err)
	}
	image, err := png.Decode(bytes.NewReader(fixture))
	if err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	config := policy.DefaultPolicies()[1].Purposes[domain.PurposeModelTraining]

	regions, err := detect.NewMockDetector().Detect(
		context.Background(), image, domain.PurposeModelTraining, config)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if len(regions) != 2 {
		t.Fatalf("expected 2 proposed regions, got %d: %#v", len(regions), regions)
	}

	byKind := make(map[domain.MaskKind]detect.ProposedRegion)
	for _, region := range regions {
		if region.Rect.Width <= 0 || region.Rect.Height <= 0 {
			t.Fatalf("invalid rect: %#v", region.Rect)
		}
		if region.Confidence != 0.98 {
			t.Fatalf("unexpected confidence: %v", region.Confidence)
		}
		byKind[region.Kind] = region
	}

	personal, ok := byKind[domain.KindPersonalInfo]
	if !ok {
		t.Fatalf("missing personal region: %#v", regions)
	}
	if personal.Rect != (domain.Rect{X: 20, Y: 30, Width: 80, Height: 40}) {
		t.Fatalf("personal rect = %#v", personal.Rect)
	}
	internal, ok := byKind[domain.KindInternalID]
	if !ok {
		t.Fatalf("missing internal identifier region: %#v", regions)
	}
	if internal.Rect != (domain.Rect{X: 200, Y: 120, Width: 90, Height: 50}) {
		t.Fatalf("internal rect = %#v", internal.Rect)
	}
}

func TestMockDetectorFiltersByPurposePolicy(t *testing.T) {
	t.Parallel()

	fixture, err := imaging.NewSensitiveFixturePNG()
	if err != nil {
		t.Fatalf("create fixture: %v", err)
	}
	image, err := png.Decode(bytes.NewReader(fixture))
	if err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	config := policy.PurposeConfig{
		AllowedKinds:  []domain.MaskKind{domain.KindPersonalInfo},
		RequiredKinds: []domain.MaskKind{domain.KindPersonalInfo},
	}
	regions, err := detect.NewMockDetector().Detect(
		context.Background(), image, domain.PurposeModelInference, config)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if len(regions) != 1 || regions[0].Kind != domain.KindPersonalInfo {
		t.Fatalf("expected only personal region, got %#v", regions)
	}
}
