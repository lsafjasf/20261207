package main

import (
	"image"
	"math"
)

// Point is a coordinate in the captured (original) image.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Transform maps rectified scene coordinates to captured image
// coordinates: rotate by Angle around (Cx,Cy), then translate.
type Transform struct {
	Angle float64
	Cx    float64
	Cy    float64
	Tx    float64
	Ty    float64
}

func (t Transform) Forward(p Point) Point {
	s, c := math.Sin(t.Angle), math.Cos(t.Angle)
	dx, dy := p.X-t.Cx, p.Y-t.Cy
	return Point{
		X: t.Cx + dx*c - dy*s + t.Tx,
		Y: t.Cy + dx*s + dy*c + t.Ty,
	}
}

func (t Transform) Inverse(p Point) Point {
	s, c := math.Sin(t.Angle), math.Cos(t.Angle)
	dx, dy := p.X-t.Tx-t.Cx, p.Y-t.Ty-t.Cy
	return Point{
		X: t.Cx + dx*c + dy*s,
		Y: t.Cy - dx*s + dy*c,
	}
}

// sampleGray bilinearly samples img at (x,y). ok is false when the
// point falls outside the image (invalid pixel).
func sampleGray(img *image.Gray, x, y float64) (uint8, bool) {
	b := img.Bounds()
	fx, fy := math.Floor(x), math.Floor(y)
	x0, y0 := int(fx), int(fy)
	if x0 < b.Min.X || y0 < b.Min.Y || x0+1 > b.Max.X-1 || y0+1 > b.Max.Y-1 {
		if x0 < b.Min.X || y0 < b.Min.Y || x0 >= b.Max.X || y0 >= b.Max.Y {
			return 0, false
		}
		return img.GrayAt(x0, y0).Y, true
	}
	ax, ay := x-fx, y-fy
	c00 := float64(img.GrayAt(x0, y0).Y)
	c10 := float64(img.GrayAt(x0+1, y0).Y)
	c01 := float64(img.GrayAt(x0, y0+1).Y)
	c11 := float64(img.GrayAt(x0+1, y0+1).Y)
	v := c00*(1-ax)*(1-ay) + c10*ax*(1-ay) + c01*(1-ax)*ay + c11*ax*ay
	return uint8(math.Round(v)), true
}

// quadDrift returns the mean and max corner distance between two quads.
func quadDrift(a, b []Point) (mean, max float64) {
	if len(a) != 4 || len(b) != 4 {
		return 0, 0
	}
	for i := range a {
		d := math.Hypot(a[i].X-b[i].X, a[i].Y-b[i].Y)
		mean += d
		if d > max {
			max = d
		}
	}
	return mean / 4, max
}

// skewIoU approximates how much a quad is skewed relative to the
// axis-aligned rect it came from: IoU of the quad's bounding box with
// the reference rect. 1 means perfectly aligned.
func skewIoU(quad []Point, w, h float64) float64 {
	if len(quad) != 4 {
		return 0
	}
	minX, minY := quad[0].X, quad[0].Y
	maxX, maxY := quad[0].X, quad[0].Y
	for _, p := range quad[1:] {
		minX, minY = math.Min(minX, p.X), math.Min(minY, p.Y)
		maxX, maxY = math.Max(maxX, p.X), math.Max(maxY, p.Y)
	}
	bw, bh := maxX-minX, maxY-minY
	inter := math.Min(bw, w) * math.Min(bh, h)
	union := bw*bh + w*h - inter
	if union <= 0 {
		return 0
	}
	return inter / union
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
