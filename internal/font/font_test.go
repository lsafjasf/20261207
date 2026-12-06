package font

import (
	"image"
	"image/color"
	"testing"
)

// TestDecodeRoundTrip 验证 mock 使用的全部标签字符串在两种缩放下面
// 都能被同一字形表确定性解码（OCR 闭环）。
func TestDecodeRoundTrip(t *testing.T) {
	labels := []string{
		"0", "20", "40", "60", "80", "100",
		"Q1", "Q2", "Q3", "Q4",
		"M1", "M2", "M3", "M4", "M5", "M6",
		"REVENUE", "COST", "ALPHA", "BETA",
		"QUARTERLY", "TREND", "SALES", "MONTHLY",
	}
	for _, scale := range []int{1, 2} {
		for _, text := range labels {
			img := image.NewRGBA(image.Rect(0, 0, 400, 60))
			for i := range img.Pix {
				img.Pix[i] = 255
			}
			Draw(img, 8, 8, text, color.RGBA{R: 35, G: 39, B: 47, A: 255}, scale)
			dec := DecodeBand(img, image.Rect(0, 0, 400, 60))
			if dec.Text != text {
				t.Errorf("scale=%d text=%q decoded=%q conf=%.2f chars=%+v", scale, text, dec.Text, dec.Confidence, dec.Chars)
			}
			if dec.Confidence < 0.99 {
				t.Errorf("scale=%d text=%q confidence too low: %.3f", scale, text, dec.Confidence)
			}
			if dec.Scale != scale {
				t.Errorf("scale=%d text=%q inferred scale=%d", scale, text, dec.Scale)
			}
		}
	}
}

// TestDecodeEmptyBand 空条带不得 panic。
func TestDecodeEmptyBand(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	dec := DecodeBand(img, image.Rect(0, 0, 0, 0))
	if dec.Text != "" {
		t.Fatalf("expected empty decode, got %q", dec.Text)
	}
}

// TestWidth 验证步进宽度。
func TestWidth(t *testing.T) {
	if got := Width("ABC", 1); got != 3*6-1 {
		t.Fatalf("Width(ABC,1)=%d", got)
	}
	if got := Width("AB", 2); got != 2*12-2 {
		t.Fatalf("Width(AB,2)=%d", got)
	}
}
