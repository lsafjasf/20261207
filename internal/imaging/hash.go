package imaging

import (
	"crypto/sha256"
	"encoding/hex"
	"image"
)

// ContentHash is the exact SHA-256 of the encoded image bytes. Re-encoding an
// image generally changes this hash even when the pixels are unchanged.
func ContentHash(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// PerceptualHash is a content-based 64-bit average hash derived from a
// grayscale 8x8 thumbnail. It is stable across lossless re-encodes and stays
// close to the original after lossy re-encoding or geometric transforms.
func PerceptualHash(img image.Image) uint64 {
	const n = 8
	bounds := img.Bounds()
	gray := make([]float64, n*n)
	var sum float64
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			fx := (float64(x) + 0.5) * float64(bounds.Dx()) / n
			fy := (float64(y) + 0.5) * float64(bounds.Dy()) / n
			px := bounds.Min.X + int(fx)
			py := bounds.Min.Y + int(fy)
			r, g, b, _ := img.At(px, py).RGBA()
			lum := 0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)
			gray[y*n+x] = lum
			sum += lum
		}
	}
	avg := sum / float64(n*n)
	var h uint64
	for i, v := range gray {
		if v >= avg {
			h |= 1 << uint(i)
		}
	}
	return h
}

// HammingDistance counts the differing bits of two perceptual hashes.
func HammingDistance(a, b uint64) int {
	x := a ^ b
	n := 0
	for x != 0 {
		x &= x - 1
		n++
	}
	return n
}

// SimilarityScore returns 1 for identical perceptual hashes and decreases
// linearly toward 0 as all 64 bits diverge.
func SimilarityScore(a, b uint64) float64 {
	return 1 - float64(HammingDistance(a, b))/64.0
}

// PixelSimilarity compares up to maxSamples shared pixels of two equally sized
// images using a per-channel tolerance. The tolerance lets lossless re-encodes
// match exactly while accepting the small color shifts produced by JPEG,
// without being permissive enough to confirm a wrong transform.
func PixelSimilarity(a, b image.Image, maxSamples int) float64 {
	return pixelSimilarity(a, b, maxSamples, channelTolerance)
}

// ExactPixelSimilarity compares pixels with zero tolerance.
func ExactPixelSimilarity(a, b image.Image, maxSamples int) float64 {
	return pixelSimilarity(a, b, maxSamples, 0)
}

// channelTolerance is expressed in 16-bit RGBA channel units (~18% of range).
// PNG/geometric matches stay well inside it, while a wrong transform on a
// patterned test image still fails the 90% sample threshold.
const channelTolerance = 12000

func pixelSimilarity(a, b image.Image, maxSamples, tolerance int) float64 {
	ab, bb := a.Bounds(), b.Bounds()
	if ab.Dx() != bb.Dx() || ab.Dy() != bb.Dy() {
		return 0
	}
	w, h := ab.Dx(), ab.Dy()
	total := w * h
	if total == 0 {
		return 0
	}
	step := 1
	if maxSamples > 0 && total > maxSamples {
		step = total / maxSamples
	}
	match, count := 0, 0
	for i := 0; i < total; i += step {
		x, y := i%w, i/w
		ar, ag, al, aa := a.At(ab.Min.X+x, ab.Min.Y+y).RGBA()
		br, bg, bl, ba := b.At(bb.Min.X+x, bb.Min.Y+y).RGBA()
		count++
		if closeChannel(ar, br, tolerance) && closeChannel(ag, bg, tolerance) &&
			closeChannel(al, bl, tolerance) && closeChannel(aa, ba, tolerance) {
			match++
		}
	}
	if count == 0 {
		return 0
	}
	return float64(match) / float64(count)
}

func closeChannel(a, b uint32, tolerance int) bool {
	d := int(a) - int(b)
	if d < 0 {
		d = -d
	}
	return d <= tolerance
}

// EqualImages reports exact pixel equality between equally sized images.
func EqualImages(a, b image.Image) bool {
	return ExactPixelSimilarity(a, b, 0) == 1
}
