package main

import (
	"image"
	"math"
	"math/rand"
)

// gridMargin is the scene padding around the grid, in pixels per side.
const gridMarginRatio = 0.5

// CaptureOptions tunes the mock camera faults.
type CaptureOptions struct {
	AngleRad  float64 `json:"angle_rad"` // 0 means: pick a random tilt
	Glare     bool    `json:"glare"`
	Occlusion bool    `json:"occlusion"`
	Seed      int64   `json:"seed"`
}

// Sample is one mock photograph of the table.
type Sample struct {
	Img     *image.Gray // captured (tilted) image
	T       Transform   // scene -> captured
	Angle   float64
	Margin  int
	CellPx  int
	Rows    int
	Cols    int
	Glare   bool
	OcclRow int // occluded cell, -1 when none
	OcclCol int
}

// MockCamera synthesizes tilted, glared, partially occluded table
// photos locally. It knows the ground-truth digits of the session.
type MockCamera struct {
	Digits [][]int
}

// NewMockCamera creates a camera for a rows x cols table, filling it
// with random digits from the seeded RNG.
func NewMockCamera(rows, cols int, rng *rand.Rand) *MockCamera {
	d := make([][]int, rows)
	for r := range d {
		d[r] = make([]int, cols)
		for c := range d[r] {
			d[r][c] = rng.Intn(10)
		}
	}
	return &MockCamera{Digits: d}
}

// Capture renders the rectified scene, degrades it, then rotates it by
// the requested (or a random) angle to simulate a hand-held shot.
func (mc *MockCamera) Capture(cellPx int, opts CaptureOptions) *Sample {
	rows, cols := len(mc.Digits), len(mc.Digits[0])
	rng := rand.New(rand.NewSource(opts.Seed))
	margin := int(math.Round(float64(cellPx) * gridMarginRatio))
	w, h := cols*cellPx+2*margin, rows*cellPx+2*margin

	scene := image.NewGray(image.Rect(0, 0, w, h))
	for i := range scene.Pix {
		scene.Pix[i] = 220 // paper
	}
	// grid lines
	for r := 0; r <= rows; r++ {
		y := margin + r*cellPx
		for x := margin; x < margin+cols*cellPx; x++ {
			scene.SetGray(x, y, gray(150))
		}
	}
	for c := 0; c <= cols; c++ {
		x := margin + c*cellPx
		for y := margin; y < margin+rows*cellPx; y++ {
			scene.SetGray(x, y, gray(150))
		}
	}
	// digits
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			g := renderGlyph(mc.Digits[r][c], cellPx, 220, 30)
			for y := 0; y < cellPx; y++ {
				for x := 0; x < cellPx; x++ {
					scene.SetGray(margin+c*cellPx+x, margin+r*cellPx+y, g.GrayAt(x, y))
				}
			}
		}
	}

	s := &Sample{
		Angle:   opts.AngleRad,
		Margin:  margin,
		CellPx:  cellPx,
		Rows:    rows,
		Cols:    cols,
		Glare:   opts.Glare,
		OcclRow: -1,
		OcclCol: -1,
	}
	if s.Angle == 0 {
		s.Angle = 0.15 + rng.Float64()*0.8
	}
	if opts.Glare {
		applyGlare(scene, rng)
	}
	if opts.Occlusion {
		s.OcclRow, s.OcclCol = rng.Intn(rows), rng.Intn(cols)
		applyOcclusion(scene, margin, cellPx, s.OcclRow, s.OcclCol, rng)
	}
	addNoise(scene, rng)
	s.Img, s.T = rotateScene(scene, s.Angle)
	return s
}
