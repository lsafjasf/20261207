package imaging

import (
	"testing"
)

func TestMapPointTransforms(t *testing.T) {
	t.Run("scale", func(t *testing.T) {
		tr := Transform{Kind: KindScale, ScaleX: 0.5, ScaleY: 2}
		x, y, ok := MapPoint(tr, 10, 5)
		if !ok || x != 5 || y != 10 {
			t.Fatalf("got (%d,%d,%v), want (5,10,true)", x, y, ok)
		}
	})
	t.Run("rotate90", func(t *testing.T) {
		tr := Transform{Kind: KindRotate90, SrcHeight: 100}
		x, y, ok := MapPoint(tr, 10, 20)
		if !ok || x != 79 || y != 10 {
			t.Fatalf("got (%d,%d), want (79,10)", x, y)
		}
	})
	t.Run("rotate180", func(t *testing.T) {
		tr := Transform{Kind: KindRotate180, SrcWidth: 96, SrcHeight: 96}
		x, y, ok := MapPoint(tr, 0, 0)
		if !ok || x != 95 || y != 95 {
			t.Fatalf("got (%d,%d), want (95,95)", x, y)
		}
	})
	t.Run("rotate270", func(t *testing.T) {
		tr := Transform{Kind: KindRotate270, SrcWidth: 96}
		x, y, ok := MapPoint(tr, 10, 20)
		if !ok || x != 20 || y != 85 {
			t.Fatalf("got (%d,%d), want (20,85)", x, y)
		}
	})
	t.Run("unknown never maps", func(t *testing.T) {
		if _, _, ok := MapPoint(Transform{Kind: KindUnknown}, 1, 1); ok {
			t.Fatal("unknown transform must not map points")
		}
	})
}

func TestMapRectCropInvalidatesInsteadOfDrifting(t *testing.T) {
	tr := Transform{Kind: KindCrop, CropX: 16, CropY: 12, DstWidth: 64, DstHeight: 64}

	inside := Rect{X: 30, Y: 30, Width: 10, Height: 10}
	mapped, ok := MapRect(tr, inside)
	if !ok {
		t.Fatal("fully inside crop must map")
	}
	if mapped.X != 14 || mapped.Y != 18 {
		t.Fatalf("unexpected mapped rect: %+v", mapped)
	}

	partiallyOutside := Rect{X: 10, Y: 10, Width: 20, Height: 20}
	if _, ok := MapRect(tr, partiallyOutside); ok {
		t.Fatal("partially cropped region must be invalidated, never drifted")
	}

	fullyOutside := Rect{X: 0, Y: 0, Width: 5, Height: 5}
	if _, ok := MapRect(tr, fullyOutside); ok {
		t.Fatal("fully removed region must be invalidated")
	}
}

func TestMapRectScaleRounds(t *testing.T) {
	tr := Transform{Kind: KindScale, ScaleX: 0.5, ScaleY: 0.5}
	mapped, ok := MapRect(tr, Rect{X: 7, Y: 9, Width: 11, Height: 13})
	if !ok {
		t.Fatal("scale must map")
	}
	if mapped.X != 4 || mapped.Y != 5 || mapped.Width != 6 || mapped.Height != 7 {
		t.Fatalf("unexpected scaled rect: %+v", mapped)
	}
}
