package imaging_test

import (
	"image"
	"image/color"
	"testing"

	"imagerebind/internal/imaging"
	"imagerebind/internal/mockdata"
)

func TestDetectMockSamples(t *testing.T) {
	base, samples, err := mockdata.BuildSamples()
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range samples {
		t.Run(sample.Name, func(t *testing.T) {
			decoded, err := imaging.Decode(sample.Encoded)
			if err != nil {
				t.Fatal(err)
			}
			got := imaging.Detect(base.Image, decoded.Image)
			if got.Kind != sample.Kind {
				t.Fatalf("%s: got kind %s, want %s", sample.Name, got.Kind, sample.Kind)
			}
		})
	}
}

func TestDetectUnknownOnUnrelatedImage(t *testing.T) {
	base := mockdata.BuildBase()
	other := image.NewRGBA(image.Rect(0, 0, 96, 96))
	for y := 0; y < 96; y++ {
		for x := 0; x < 96; x++ {
			other.Set(x, y, color.RGBA{R: 1, G: 2, B: 3, A: 255})
		}
	}
	if got := imaging.Detect(base, other); got.Kind != imaging.KindUnknown {
		t.Fatalf("unrelated images must be unknown, got %s", got.Kind)
	}
}

func TestPerceptualHashStableAcrossReencode(t *testing.T) {
	base, samples, err := mockdata.BuildSamples()
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range samples {
		if sample.Kind != imaging.KindReencode {
			continue
		}
		decoded, err := imaging.Decode(sample.Encoded)
		if err != nil {
			t.Fatal(err)
		}
		if d := imaging.HammingDistance(
			imaging.PerceptualHash(base.Image),
			imaging.PerceptualHash(decoded.Image),
		); d != 0 {
			t.Fatalf("re-encode perceptual hash drifted by %d bits", d)
		}
		return
	}
	t.Fatal("re-encode sample missing")
}
