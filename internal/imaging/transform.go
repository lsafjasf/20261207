package imaging

import "math"

// Kind enumerates the geometric relationships the service can bind against.
type Kind string

const (
	KindNone      Kind = "none"
	KindReencode  Kind = "reencode"
	KindScale     Kind = "scale"
	KindRotate90  Kind = "rotate90"
	KindRotate180 Kind = "rotate180"
	KindRotate270 Kind = "rotate270"
	KindCrop      Kind = "crop"
	KindUnknown   Kind = "unknown"
)

// Transform describes how a current image was derived from an original image.
// All offsets and dimensions are expressed in original image pixels unless the
// field name says otherwise.
type Transform struct {
	Kind      Kind    `json:"kind"`
	ScaleX    float64 `json:"scaleX,omitempty"`
	ScaleY    float64 `json:"scaleY,omitempty"`
	Rotation  int     `json:"rotation,omitempty"`
	CropX     int     `json:"cropX,omitempty"`
	CropY     int     `json:"cropY,omitempty"`
	SrcWidth  int     `json:"srcWidth,omitempty"`
	SrcHeight int     `json:"srcHeight,omitempty"`
	DstWidth  int     `json:"dstWidth,omitempty"`
	DstHeight int     `json:"dstHeight,omitempty"`
}

// MapPoint maps one point from original coordinates to current coordinates.
// ok is false when the point cannot be mapped, e.g. it was removed by a crop
// or the transform itself is unknown. Callers must invalidate rather than
// reuse stale coordinates in that case.
func MapPoint(t Transform, x, y int) (mx, my int, ok bool) {
	switch t.Kind {
	case KindNone, KindReencode:
		return x, y, true
	case KindScale:
		return roundCoord(float64(x) * t.ScaleX), roundCoord(float64(y) * t.ScaleY), true
	case KindRotate90:
		return t.SrcHeight - 1 - y, x, true
	case KindRotate180:
		return t.SrcWidth - 1 - x, t.SrcHeight - 1 - y, true
	case KindRotate270:
		return y, t.SrcWidth - 1 - x, true
	case KindCrop:
		px, py := x-t.CropX, y-t.CropY
		if px < 0 || py < 0 || px >= t.DstWidth || py >= t.DstHeight {
			return 0, 0, false
		}
		return px, py, true
	default:
		return 0, 0, false
	}
}

// Rect is an axis-aligned region in pixel coordinates.
type Rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// MapRect maps all four corners and returns the bounding rectangle. For crops
// the whole rectangle must survive; partially cropped regions are not allowed
// to drift, so ok is false and the caller must invalidate them.
func MapRect(t Transform, r Rect) (Rect, bool) {
	corners := [4][2]int{
		{r.X, r.Y},
		{r.X + r.Width, r.Y},
		{r.X, r.Y + r.Height},
		{r.X + r.Width, r.Y + r.Height},
	}
	minX, minY := math.MaxInt, math.MaxInt
	maxX, maxY := math.MinInt, math.MinInt
	for _, c := range corners {
		x, y, ok := MapPoint(t, c[0], c[1])
		if !ok {
			return Rect{}, false
		}
		if x < minX {
			minX = x
		}
		if y < minY {
			minY = y
		}
		if x > maxX {
			maxX = x
		}
		if y > maxY {
			maxY = y
		}
	}
	mapped := Rect{X: minX, Y: minY, Width: maxX - minX, Height: maxY - minY}
	if t.Kind == KindScale {
		mapped.Width = roundCoord(float64(r.Width) * t.ScaleX)
		mapped.Height = roundCoord(float64(r.Height) * t.ScaleY)
	}
	return mapped, true
}

func roundCoord(v float64) int {
	return int(math.Round(v))
}
