package main

import (
	"image"
	"math"
)

// CellQuad returns the four corners of cell (row,col) in captured
// (original) image coordinates: the rectified cell rect pushed back
// through the perspective transform.
func (s *Sample) CellQuad(row, col int) []Point {
	x0 := float64(s.Margin + col*s.CellPx)
	y0 := float64(s.Margin + row*s.CellPx)
	e := float64(s.CellPx)
	rect := []Point{{x0, y0}, {x0 + e, y0}, {x0 + e, y0 + e}, {x0, y0 + e}}
	quad := make([]Point, 4)
	for i, p := range rect {
		quad[i] = s.T.Forward(p)
	}
	return quad
}

// TableQuad returns the four grid corners in captured coordinates.
func (s *Sample) TableQuad() []Point {
	x0, y0 := float64(s.Margin), float64(s.Margin)
	x1 := x0 + float64(s.Cols*s.CellPx)
	y1 := y0 + float64(s.Rows*s.CellPx)
	rect := []Point{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}
	quad := make([]Point, 4)
	for i, p := range rect {
		quad[i] = s.T.Forward(p)
	}
	return quad
}

// ExtractTile rectifies one cell: it samples the captured image back
// into an upright cellPx x cellPx tile. invalid is the fraction of
// pixels that fell outside the captured frame.
func (s *Sample) ExtractTile(row, col int) (tile *image.Gray, invalid float64) {
	tile = image.NewGray(image.Rect(0, 0, s.CellPx, s.CellPx))
	x0 := float64(s.Margin + col*s.CellPx)
	y0 := float64(s.Margin + row*s.CellPx)
	var bad int
	for y := 0; y < s.CellPx; y++ {
		for x := 0; x < s.CellPx; x++ {
			p := s.T.Forward(Point{x0 + float64(x), y0 + float64(y)})
			v, ok := sampleGray(s.Img, p.X, p.Y)
			if !ok {
				bad++
				v = 0
			}
			tile.SetGray(x, y, gray(v))
		}
	}
	return tile, float64(bad) / float64(s.CellPx*s.CellPx)
}

// Factors are the quality measurements behind a confidence score.
type Factors struct {
	DarkFraction    float64 `json:"dark_fraction"`
	GlareFraction   float64 `json:"glare_fraction"`
	InvalidFraction float64 `json:"invalid_fraction"`
	IoU             float64 `json:"iou"`
	Margin          float64 `json:"margin"`
}

// measureFactors computes dark/glare fractions from the rectified tile
// and combines them with sampling validity and grid skew.
func measureFactors(tile *image.Gray, invalid, iou, margin float64) Factors {
	var dark, glare int
	for _, p := range tile.Pix {
		if p < 80 {
			dark++
		}
		if p > 240 {
			glare++
		}
	}
	n := float64(len(tile.Pix))
	return Factors{
		DarkFraction:    round2(float64(dark) / n),
		GlareFraction:   round2(float64(glare) / n),
		InvalidFraction: round2(invalid),
		IoU:             round2(iou),
		Margin:          round2(margin),
	}
}

// recognize matches the rectified tile against the ten digit
// templates. It returns the best digit and the score margin between
// the best and the runner-up.
func recognize(tile *image.Gray, cellPx int) (digit int, margin float64) {
	best, second := -1.0, -1.0
	for d := 0; d < 10; d++ {
		tpl := renderGlyph(d, cellPx, 220, 30)
		var agree int
		for i, p := range tile.Pix {
			if (p < 128) == (tpl.Pix[i] < 128) {
				agree++
			}
		}
		score := float64(agree) / float64(len(tile.Pix))
		if score > best {
			best, second, digit = score, best, d
		} else if score > second {
			second = score
		}
	}
	return digit, math.Max(0, best-second)
}

// confidenceFrom converts quality factors into a 0..1 confidence.
func confidenceFrom(f Factors) float64 {
	c := 0.95
	c -= 0.6 * f.DarkFraction
	c -= 0.5 * f.GlareFraction
	c -= 0.8 * f.InvalidFraction
	if f.Margin < 0.05 {
		c -= 0.15
	}
	if c < 0.05 {
		c = 0.05
	}
	if c > 0.99 {
		c = 0.99
	}
	return round2(c)
}

// flagsFrom lists the degradation flags worth surfacing.
func flagsFrom(f Factors) []string {
	var flags []string
	if f.GlareFraction > 0.2 {
		flags = append(flags, "glare")
	}
	if f.DarkFraction > 0.3 {
		flags = append(flags, "occlusion")
	}
	if f.InvalidFraction > 0.05 {
		flags = append(flags, "out_of_frame")
	}
	if f.Margin < 0.05 {
		flags = append(flags, "low_margin")
	}
	return flags
}
