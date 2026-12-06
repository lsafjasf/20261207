package main

import (
	"fmt"
	"math/rand"
)

// Drawing styles the local mock can supply.
var MockStyles = []string{"standard", "compact", "handdrawn"}

// MockDetector simulates feature extraction over a floor plan screenshot.
// It is deterministic per (drawingID, version, style) so repeated runs of
// the same drawing version yield the same coordinates.
type MockDetector struct{}

// classify maps graphical features to a unified category. Symbols whose
// traits are ambiguous stay unclassified.
func classify(f Features) (Category, float64) {
	doorScore := f.ArcRatio * 0.7
	if f.StrokeCount >= 2 && f.StrokeCount <= 4 {
		doorScore += 0.2
	}
	windowScore := 0.0
	if f.AspectRatio > 2.5 {
		windowScore += 0.6
	}
	if f.StrokeCount >= 4 {
		windowScore += 0.3
	}
	signScore := 0.0
	if f.HasArrow {
		signScore += 0.8
	}

	best, bestVal := CategoryUnclassified, 0.0
	for _, cand := range []struct {
		cat Category
		val float64
	}{
		{CategoryDoor, doorScore},
		{CategoryWindow, windowScore},
		{CategoryEvacSign, signScore},
	} {
		if cand.val > bestVal {
			best, bestVal = cand.cat, cand.val
		}
	}
	// Ambiguous symbols keep no classification.
	if bestVal < 0.55 {
		return CategoryUnclassified, bestVal
	}
	return best, bestVal
}

// Detect generates detections for one drawing version in a given style.
func (MockDetector) Detect(drawingID string, version int, style string, count int) []Detection {
	seed := int64(version*7919 + count*31 + len(drawingID))
	for _, c := range drawingID + style {
		seed = seed*131 + int64(c)
	}
	rng := rand.New(rand.NewSource(seed))

	out := make([]Detection, 0, count)
	for i := 0; i < count; i++ {
		f := Features{
			StrokeCount: 1 + rng.Intn(6),
			ArcRatio:    rng.Float64(),
			AspectRatio: 0.5 + rng.Float64()*4,
			HasArrow:    rng.Float64() < 0.25,
			Style:       style,
		}
		// Style skews feature distributions so different drafting styles
		// produce recognizably different symbols.
		switch style {
		case "compact":
			f.AspectRatio *= 0.6
			f.StrokeCount = 1 + rng.Intn(3)
		case "handdrawn":
			f.ArcRatio = rng.Float64() * 0.5
		}
		cat, conf := classify(f)
		x := rng.Float64() * 2000
		y := rng.Float64() * 1400
		w := 20 + rng.Float64()*80
		h := 20 + rng.Float64()*80
		out = append(out, Detection{
			ID:             fmt.Sprintf("det-%s-v%d-%s-%03d", drawingID, version, style, i),
			DrawingID:      drawingID,
			DrawingVersion: version,
			Category:       cat,
			BBox:           Box{Min: Point{X: x, Y: y}, Max: Point{X: x + w, Y: y + h}},
			Confidence:     conf,
			Features:       f,
			Status:         StatusPending,
		})
	}
	return out
}
