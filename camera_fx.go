package main

import (
	"image"
	"image/color"
	"math"
	"math/rand"
)

// applyGlare washes out an elliptical patch toward white.
func applyGlare(img *image.Gray, rng *rand.Rand) {
	b := img.Bounds()
	cx := float64(b.Dx()) * (0.3 + 0.4*rng.Float64())
	cy := float64(b.Dy()) * (0.3 + 0.4*rng.Float64())
	rx := float64(b.Dx()) * 0.28
	ry := float64(b.Dy()) * 0.28
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			dx, dy := (float64(x)-cx)/rx, (float64(y)-cy)/ry
			d := dx*dx + dy*dy
			if d >= 1 {
				continue
			}
			k := 0.85 * (1 - d)
			v := float64(img.GrayAt(x, y).Y)
			img.SetGray(x, y, gray(uint8(math.Round(v+(255-v)*k))))
		}
	}
}

// applyOcclusion drops a dark opaque block over part of one cell.
func applyOcclusion(img *image.Gray, margin, cellPx, row, col int, rng *rand.Rand) {
	x0 := margin + col*cellPx + cellPx/4
	y0 := margin + row*cellPx + cellPx/4
	w := cellPx/2 + rng.Intn(cellPx/3)
	h := cellPx/2 + rng.Intn(cellPx/3)
	for y := y0; y < y0+h; y++ {
		for x := x0; x < x0+w; x++ {
			img.SetGray(x, y, gray(60))
		}
	}
}

func addNoise(img *image.Gray, rng *rand.Rand) {
	for i, p := range img.Pix {
		n := int(p) + rng.Intn(17) - 8
		if n < 0 {
			n = 0
		}
		if n > 255 {
			n = 255
		}
		img.Pix[i] = uint8(n)
	}
}

// rotateScene renders the scene rotated by angle around its center
// into a canvas large enough to hold every corner.
func rotateScene(scene *image.Gray, angle float64) (*image.Gray, Transform) {
	b := scene.Bounds()
	cx, cy := float64(b.Dx())/2, float64(b.Dy())/2
	t := Transform{Angle: angle, Cx: cx, Cy: cy}
	corners := []Point{{0, 0}, {float64(b.Dx()), 0}, {float64(b.Dx()), float64(b.Dy())}, {0, float64(b.Dy())}}
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, p := range corners {
		q := t.Forward(p)
		minX, minY = math.Min(minX, q.X), math.Min(minY, q.Y)
		maxX, maxY = math.Max(maxX, q.X), math.Max(maxY, q.Y)
	}
	t.Tx, t.Ty = -minX, -minY
	out := image.NewGray(image.Rect(0, 0, int(math.Ceil(maxX-minX)), int(math.Ceil(maxY-minY))))
	for y := 0; y < out.Bounds().Dy(); y++ {
		for x := 0; x < out.Bounds().Dx(); x++ {
			src := t.Inverse(Point{float64(x), float64(y)})
			if v, ok := sampleGray(scene, src.X, src.Y); ok {
				out.SetGray(x, y, gray(v))
			}
		}
	}
	return out, t
}

func gray(v uint8) color.Gray { return color.Gray{Y: v} }
