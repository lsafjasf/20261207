package extract

import (
	"fmt"
	"image"
	"image/color"
	"sort"

	"github.com/lsafjasf/20261207/internal/chart"
	"github.com/lsafjasf/20261207/internal/font"
	"github.com/lsafjasf/20261207/internal/vision"
)

// LegendGeom 是图例色块 + 解码名称。
type LegendGeom struct {
	Name        string
	Color       color.RGBA
	Hex         string
	Swatch      chart.Rect
	TextConf    float64
	NameDecoded bool
}

// Hit 是一个检测到的柱体或折线点位的像素几何。
type Hit struct {
	Hex    string
	Color  color.RGBA
	Rect   chart.Rect
	X      int
	Y      int
	Pixels int
	Kind   string
}

func isSaturated(c color.Color) bool {
	r, g, b := vision.RGB(c)
	mx := max3(r, g, b)
	mn := min3(r, g, b)
	return int(mx)-int(mn) >= 45 && mx >= 120
}

func max3(a, b, c uint8) uint8 {
	m := a
	if b > m {
		m = b
	}
	if c > m {
		m = c
	}
	return m
}

func min3(a, b, c uint8) uint8 {
	m := a
	if b < m {
		m = b
	}
	if c < m {
		m = c
	}
	return m
}

// swatchBox 是检测到的图例色块（解码文字前的中间结构）。
type swatchBox struct {
	bbox  image.Rectangle
	color color.RGBA
	n     int
}

// detectLegend 在顶部条带中找彩色色块并解码右侧图例文字。
// 每个色块的文字条带右界截止到下一个色块，避免把后续图例名称拼进来。
func detectLegend(img *image.RGBA, band image.Rectangle) ([]LegendGeom, []chart.Failure) {
	var failures []chart.Failure
	band = band.Intersect(img.Bounds())
	colCount := make([]int, band.Dx())
	for x := band.Min.X; x < band.Max.X; x++ {
		for y := band.Min.Y; y < band.Max.Y; y++ {
			if isSaturated(img.RGBAAt(x, y)) {
				colCount[x-band.Min.X]++
			}
		}
	}
	type run struct{ x0, x1 int }
	var runs []run
	inRun := false
	for i, cnt := range colCount {
		if cnt >= 5 && !inRun {
			runs = append(runs, run{x0: band.Min.X + i})
			inRun = true
		}
		if cnt < 5 && inRun {
			runs[len(runs)-1].x1 = band.Min.X + i
			inRun = false
		}
	}
	if inRun {
		runs[len(runs)-1].x1 = band.Max.X
	}
	var boxes []swatchBox
	for _, rn := range runs {
		bx0, by0, bx1, by1 := rn.x1, band.Max.Y, rn.x0, band.Min.Y
		for y := band.Min.Y; y < band.Max.Y; y++ {
			for x := rn.x0; x < rn.x1; x++ {
				if isSaturated(img.RGBAAt(x, y)) {
					bx0 = minI(bx0, x)
					bx1 = maxI(bx1, x)
					by0 = minI(by0, y)
					by1 = maxI(by1, y)
				}
			}
		}
		if bx1 < bx0 {
			continue
		}
		bbox := image.Rect(bx0, by0, bx1+1, by1+1)
		avg, n := vision.AvgColor(img, bbox, isSaturated)
		if n < 20 {
			continue
		}
		boxes = append(boxes, swatchBox{bbox: bbox, color: avg, n: n})
	}
	sort.Slice(boxes, func(i, j int) bool { return boxes[i].bbox.Min.X < boxes[j].bbox.Min.X })

	var legends []LegendGeom
	for i, sb := range boxes {
		right := img.Bounds().Max.X - 2
		if i+1 < len(boxes) {
			right = boxes[i+1].bbox.Min.X - 6
		}
		textBand := image.Rect(sb.bbox.Max.X+4, sb.bbox.Min.Y-4, right, sb.bbox.Max.Y+4)
		dec := font.DecodeBand(img, textBand)
		hex := vision.Hex(sb.color)
		lg := LegendGeom{
			Color: sb.color, Hex: hex,
			Swatch:      toChartRect(sb.bbox),
			TextConf:    dec.Confidence,
			Name:        dec.Text,
			NameDecoded: dec.Text != "" && dec.Confidence >= 0.8,
		}
		if !lg.NameDecoded {
			lg.Name = "LEGEND-" + hex
			failures = append(failures, chart.Failure{
				Code: "legend_label_decode_failed", Stage: "extract",
				Message: "图例文字解码失败，改用色块颜色标识系列",
				Detail:  fmt.Sprintf("swatch=%s decoded=%q confidence=%.2f", hex, dec.Text, dec.Confidence),
			})
		}
		legends = append(legends, lg)
	}
	return legends, failures
}

func minI(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxI(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// colorMaskRect 返回区域内与目标色距离 ≤ tol 的像素包围盒与计数。
func colorComponent(img *image.RGBA, region image.Rectangle, target color.Color, tol float64) (image.Rectangle, int) {
	region = region.Intersect(img.Bounds())
	bx0, by0, bx1, by1 := region.Max.X, region.Max.Y, region.Min.X, region.Min.Y
	n := 0
	for y := region.Min.Y; y < region.Max.Y; y++ {
		for x := region.Min.X; x < region.Max.X; x++ {
			if vision.ColorDist(img.RGBAAt(x, y), target) <= tol {
				n++
				if x < bx0 {
					bx0 = x
				}
				if x > bx1 {
					bx1 = x
				}
				if y < by0 {
					by0 = y
				}
				if y > by1 {
					by1 = y
				}
			}
		}
	}
	if n == 0 {
		return image.Rectangle{}, 0
	}
	return image.Rect(bx0, by0, bx1+1, by1+1), n
}

// detectBarHits 按图例颜色在绘图区找柱状矩形（列投影 + 包围盒 + 基线校验）。
func detectBarHits(img *image.RGBA, yAxis AxisGeom, legends []LegendGeom) []Hit {
	region := image.Rect(yAxis.Plot.MinX-2, yAxis.Plot.MinY-2, img.Bounds().Max.X, yAxis.Plot.MaxY+4)
	var hits []Hit
	for _, lg := range legends {
		colCount := make([]int, region.Dx())
		for x := region.Min.X; x < region.Max.X; x++ {
			for y := region.Min.Y; y < region.Max.Y; y++ {
				if vision.ColorDist(img.RGBAAt(x, y), lg.Color) <= 45 {
					colCount[x-region.Min.X]++
				}
			}
		}
		type run struct{ x0, x1 int }
		var runs []run
		inRun := false
		for i, cnt := range colCount {
			if cnt >= 6 && !inRun {
				runs = append(runs, run{x0: region.Min.X + i})
				inRun = true
			}
			if cnt < 6 && inRun {
				runs[len(runs)-1].x1 = region.Min.X + i
				inRun = false
			}
		}
		if inRun {
			runs[len(runs)-1].x1 = region.Max.X
		}
		for _, rn := range runs {
			compRegion := image.Rect(rn.x0, region.Min.Y, rn.x1, region.Max.Y)
			bbox, n := colorComponent(img, compRegion, lg.Color, 45)
			if n < 40 || bbox.Dx() < 4 || bbox.Dy() < 8 {
				continue
			}
			if bbox.Max.Y < yAxis.AxisLine.MaxY-4 {
				continue // 柱体必须落在基线附近
			}
			hits = append(hits, Hit{
				Hex: lg.Hex, Color: lg.Color, Kind: "bar",
				Rect: toChartRect(bbox), X: (bbox.Min.X + bbox.Max.X) / 2, Y: bbox.Min.Y, Pixels: n,
			})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Hex != hits[j].Hex {
			return hits[i].Hex < hits[j].Hex
		}
		return hits[i].X < hits[j].X
	})
	return hits
}

// detectPointHits 在每个 x 类目刻度附近找折线标记中心。
func detectPointHits(img *image.RGBA, yAxis AxisGeom, xAxis AxisGeom, legends []LegendGeom) []Hit {
	var hits []Hit
	for _, lg := range legends {
		for _, xt := range xAxis.Ticks {
			cx := xt.Pixel
			win := image.Rect(cx-10, yAxis.Plot.MinY-2, cx+11, yAxis.Plot.MaxY+4)
			bbox, n := colorComponent(img, win, lg.Color, 45)
			if n < 10 {
				continue
			}
			// 取标记中心列带的纵向跨度中点作为点位 y。
			cyMin, cyMax := img.Bounds().Max.Y, -1
			for y := win.Min.Y; y < win.Max.Y; y++ {
				for x := cx - 2; x <= cx+2; x++ {
					if vision.ColorDist(img.RGBAAt(x, y), lg.Color) <= 45 {
						if y < cyMin {
							cyMin = y
						}
						if y > cyMax {
							cyMax = y
						}
						break
					}
				}
			}
			cy := (bbox.Min.Y + bbox.Max.Y) / 2
			if cyMax >= 0 {
				cy = (cyMin + cyMax) / 2
			}
			hits = append(hits, Hit{
				Hex: lg.Hex, Color: lg.Color, Kind: "line_point",
				Rect: toChartRect(bbox), X: cx, Y: cy, Pixels: n,
			})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Hex != hits[j].Hex {
			return hits[i].Hex < hits[j].Hex
		}
		return hits[i].X < hits[j].X
	})
	return hits
}
