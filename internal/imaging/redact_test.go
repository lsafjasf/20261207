package imaging_test

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"redaction-gateway/internal/domain"
	"redaction-gateway/internal/imaging"
)

func TestRedactToPNGBlackensRegionAndPreservesDimensions(t *testing.T) {
	t.Parallel()

	fixture, err := imaging.NewSensitiveFixturePNG()
	if err != nil {
		t.Fatalf("create fixture: %v", err)
	}
	source, err := png.Decode(bytes.NewReader(fixture))
	if err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	regions := []domain.Region{{
		ID:   "manual-test",
		Kind: domain.KindPersonalInfo,
		Rect: domain.Rect{X: 20, Y: 30, Width: 80, Height: 40},
	}}

	result, err := imaging.RedactToPNG(source, regions)
	if err != nil {
		t.Fatalf("redact: %v", err)
	}
	redacted, err := png.Decode(bytes.NewReader(result.PNG))
	if err != nil {
		t.Fatalf("decode redacted PNG: %v", err)
	}
	if redacted.Bounds().Dx() != imaging.FixtureWidth || redacted.Bounds().Dy() != imaging.FixtureHeight {
		t.Fatalf("dimensions = %v", redacted.Bounds())
	}

	blackPoints := []image.Point{{X: 20, Y: 30}, {X: 50, Y: 50}, {X: 99, Y: 69}}
	for _, point := range blackPoints {
		red, green, blue, alpha := redacted.At(point.X, point.Y).RGBA()
		if red != 0 || green != 0 || blue != 0 || alpha != 65535 {
			t.Fatalf("point %v not opaque black: r=%d g=%d b=%d a=%d", point, red, green, blue, alpha)
		}
	}

	red, green, blue, alpha := redacted.At(5, 5).RGBA()
	if red != 65535 || green != 65535 || blue != 65535 || alpha != 65535 {
		t.Fatalf("outside region changed: r=%d g=%d b=%d a=%d", red, green, blue, alpha)
	}
	if len(result.MaskedRects) != 1 || result.MaskedRects[0] != regions[0].Rect {
		t.Fatalf("masked rects = %#v", result.MaskedRects)
	}
}

func TestRedactToPNGRejectsOutOfBoundsRegion(t *testing.T) {
	t.Parallel()

	fixture, err := imaging.NewSensitiveFixturePNG()
	if err != nil {
		t.Fatalf("create fixture: %v", err)
	}
	source, err := png.Decode(bytes.NewReader(fixture))
	if err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	_, err = imaging.RedactToPNG(source, []domain.Region{{
		ID:   "bad",
		Rect: domain.Rect{X: 300, Y: 180, Width: 40, Height: 40},
	}})
	if err == nil {
		t.Fatal("expected out-of-bounds error")
	}
}
