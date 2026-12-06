package mock

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/lsafjasf/20261207/internal/font"
)

// Render 把规格绘制为一张确定性的 RGBA 截图。
func Render(spec ChartSpec) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, spec.Width, spec.Height))
	fillRect(img, img.Bounds(), color.RGBA{R: 255, G: 255, B: 255, A: 255})
	if spec.Broken {
		renderBroken(img, spec)
		return img
	}

	layout := spec.Layout()
	drawGrid(img, layout)
	drawAxes(img, layout)
	drawTickMarksAndLabels(img, layout)
	drawLegend(img, layout)
	if spec.Kind == "bar" {
		drawBars(img, layout)
		drawOcclusions(img, layout)
	} else {
		drawLines(img, layout)
	}
	font.DrawCentered(img, spec.Width/2, layout.TitleY, spec.Title, ColInk, layout.Scale)
	return img
}

func fillRect(img *image.RGBA, r image.Rectangle, c color.Color) {
	r = r.Intersect(img.Bounds())
	cr := color.RGBAModel.Convert(c).(color.RGBA)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, cr)
		}
	}
}

func fillDisc(img *image.RGBA, cx, cy, radius int, c color.Color) {
	cr := color.RGBAModel.Convert(c).(color.RGBA)
	for y := cy - radius; y <= cy+radius; y++ {
		for x := cx - radius; x <= cx+radius; x++ {
			dx, dy := x-cx, y-cy
			if dx*dx+dy*dy <= radius*radius && image.Pt(x, y).In(img.Bounds()) {
				img.SetRGBA(x, y, cr)
			}
		}
	}
}

// drawSegment 用阶梯步长绘制粗线段（标准库无画线 API）。
func drawSegment(img *image.RGBA, x0, y0, x1, y1, thick int, c color.Color) {
	dx := math.Abs(float64(x1 - x0))
	dy := math.Abs(float64(y1 - y0))
	steps := int(math.Max(dx, dy)) + 1
	if steps < 1 {
		steps = 1
	}
	half := thick / 2
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x := int(float64(x0) + float64(x1-x0)*t + 0.5)
		y := int(float64(y0) + float64(y1-y0)*t + 0.5)
		fillRect(img, image.Rect(x-half, y-half, x-half+thick, y-half+thick), c)
	}
}

func drawGrid(img *image.RGBA, l Layout) {
	for _, ty := range l.YTickY {
		fillRect(img, image.Rect(l.AxisX+2, ty, l.Plot.Max.X, ty+1), ColGrid)
	}
}

func drawAxes(img *image.RGBA, l Layout) {
	thick := 2
	fillRect(img, image.Rect(l.AxisX, l.Plot.Min.Y, l.AxisX+thick, l.AxisY+thick), ColInk)
	fillRect(img, image.Rect(l.Plot.Min.X, l.AxisY, l.Plot.Max.X+thick, l.AxisY+thick), ColInk)
}

func drawTickMarksAndLabels(img *image.RGBA, l Layout) {
	ui := l.Scale
	for i, tv := range l.Spec.YTicks {
		ty := l.YTickY[i]
		fillRect(img, image.Rect(l.AxisX-l.TickLen, ty, l.AxisX+2, ty+2), ColInk)
		label := formatTick(tv)
		labelY := ty - (7*ui)/2 + 1
		font.DrawRight(img, l.AxisX-l.TickLen-6, labelY, label, ColInk, ui)
	}
	for i, cat := range l.Spec.Categories {
		cx := l.CategoryX[i]
		fillRect(img, image.Rect(cx, l.AxisY+2, cx+2, l.AxisY+2+l.TickLen), ColInk)
		labelY := l.AxisY + 2 + l.TickLen + 4
		font.DrawCentered(img, cx+1, labelY, cat, ColInk, ui)
	}
}

func formatTick(v float64) string {
	if v == math.Trunc(v) {
		return strconv.Itoa(int(v))
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func drawLegend(img *image.RGBA, l Layout) {
	for _, lb := range l.Legend {
		fillRect(img, lb.Swatch, lb.Color)
		font.Draw(img, lb.Swatch.Max.X+6*l.Scale, lb.TextTop, lb.Name, ColInk, l.Scale)
	}
}

func drawBars(img *image.RGBA, l Layout) {
	for _, b := range l.Bars {
		fillRect(img, b.Rect, b.Color)
	}
}

func drawOcclusions(img *image.RGBA, l Layout) {
	for _, oc := range l.Spec.Occlusions {
		for _, b := range l.Bars {
			if b.SeriesIndex == oc.SeriesIndex && b.CategoryIndex == oc.CategoryIndex {
				cover := b.Rect.Add(image.Pt(-2, -2))
				cover.Max = cover.Max.Add(image.Pt(2, 2))
				fillRect(img, cover, ColCover)
				fillRect(img, image.Rect(cover.Min.X, cover.Min.Y, cover.Max.X, cover.Min.Y+1), ColCoverEdge)
				fillRect(img, image.Rect(cover.Min.X, cover.Max.Y-1, cover.Max.X, cover.Max.Y), ColCoverEdge)
			}
		}
	}
}

func drawLines(img *image.RGBA, l Layout) {
	for j, ser := range l.Spec.Series {
		pts := make([]PointBox, 0, len(l.Spec.Categories))
		for _, p := range l.Points {
			if p.SeriesIndex == j {
				pts = append(pts, p)
			}
		}
		for i := 0; i+1 < len(pts); i++ {
			drawSegment(img, pts[i].X, pts[i].Y, pts[i+1].X, pts[i+1].Y, l.LineWidth, ser.Color)
		}
	}
	// 先画完所有折线，再统一画标记，避免后画系列的线段盖住标记中心。
	for _, p := range l.Points {
		fillDisc(img, p.X, p.Y, l.MarkerR+2, color.RGBA{R: 255, G: 255, B: 255, A: 255})
		fillDisc(img, p.X, p.Y, l.MarkerR, p.Color)
	}
}

// renderBroken 绘制一张坐标轴被裁掉的截图：只有标题、图例与漂浮柱体。
func renderBroken(img *image.RGBA, spec ChartSpec) {
	ui := spec.UIScale
	font.DrawCentered(img, spec.Width/2, 14, spec.Title, ColInk, ui)
	legend := spec.Layout().Legend
	legY := 56
	x := 40
	for _, lb := range legend {
		sw := image.Rect(x, legY, x+lb.Swatch.Dx(), legY+lb.Swatch.Dy())
		fillRect(img, sw, lb.Color)
		textW := font.Width(lb.Name, ui)
		font.Draw(img, sw.Max.X+6*ui, legY+(lb.Swatch.Dy()-7*ui)/2, lb.Name, ColInk, ui)
		x = sw.Max.X + 6*ui + textW + 28
	}
	baseline := spec.Height - 40
	floating := []struct {
		x0, w, top int
		c          color.Color
	}{
		{70, 46, baseline - 150, ColBlue},
		{150, 46, baseline - 96, ColOrange},
		{260, 46, baseline - 128, ColBlue},
		{340, 46, baseline - 70, ColOrange},
	}
	for _, b := range floating {
		fillRect(img, image.Rect(b.x0, b.top, b.x0+b.w, baseline), b.c)
	}
}
