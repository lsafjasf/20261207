package extract

import (
	"fmt"
	"image"
	"sort"
	"strconv"
	"strings"

	"github.com/lsafjasf/20261207/internal/chart"
	"github.com/lsafjasf/20261207/internal/font"
)

// TickGeom 是单个刻度的像素位置与标签解码结果。
type TickGeom struct {
	Pixel    int
	Label    string
	Value    float64
	Category string
	OCRConf  float64
	DecodeOK bool
	Band     chart.Rect
}

// Mapping 是像素坐标 ↔ 数值的线性映射拟合结果。
type Mapping struct {
	Slope     float64
	Intercept float64
	Residual  float64
	TickStep  float64
	PxPerTick float64
	PxPerUnit float64
}

// AxisGeom 是一条轴的完整提取结果。
type AxisGeom struct {
	Detected bool
	AxisLine chart.Rect
	Plot     chart.Rect
	Ticks    []TickGeom
	Mapping  Mapping
	Failures []chart.Failure
}

const (
	inkMinChannel = 115
	tickWindow    = 14
)

func darkAt(img *image.RGBA, x, y int) bool {
	if !image.Pt(x, y).In(img.Bounds()) {
		return false
	}
	return font.IsInk(img.RGBAAt(x, y))
}

// longestVerticalRun 返回列 x 上最长连续墨迹段长度及其起止行。
func longestVerticalRun(img *image.RGBA, x int) (length, top, bottom int) {
	b := img.Bounds()
	cur, curTop := 0, 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		if darkAt(img, x, y) {
			if cur == 0 {
				curTop = y
			}
			cur++
			if cur > length {
				length, top, bottom = cur, curTop, y
			}
		} else {
			cur = 0
		}
	}
	return
}

// longestHorizontalRun 返回行 y 上最长连续墨迹段长度及其起止列。
func longestHorizontalRun(img *image.RGBA, y int) (length, left, right int) {
	b := img.Bounds()
	cur, curLeft := 0, 0
	for x := b.Min.X; x < b.Max.X; x++ {
		if darkAt(img, x, y) {
			if cur == 0 {
				curLeft = x
			}
			cur++
			if cur > length {
				length, left, right = cur, curLeft, x
			}
		} else {
			cur = 0
		}
	}
	return
}

// detectYAxis 检测纵向 y 轴线、刻度与数值标签。
func detectYAxis(img *image.RGBA) AxisGeom {
	g := AxisGeom{}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	minRun := int(float64(h) * 0.30)
	bestX, bestLen := -1, 0
	for x := 0; x < w; x++ {
		length, _, _ := longestVerticalRun(img, x)
		if length > bestLen {
			bestLen, bestX = length, x
		}
	}
	if bestX < 0 || bestLen < minRun {
		g.Failures = append(g.Failures, chart.Failure{
			Code: "axis_y_not_found", Stage: "extract",
			Message: "未检测到足够长的纵向 y 轴线，轴坐标读取失败",
			Detail:  fmt.Sprintf("bestColumn=%d longestRun=%d minRequired=%d image=%dx%d", bestX, bestLen, minRun, w, h),
		})
		return g
	}
	axisX := bestX
	// 用轴线两列并集精修起止行。
	yTop, yBottom := h, -1
	for x := axisX; x <= axisX+1 && x < w; x++ {
		_, top, bottom := longestVerticalRun(img, x)
		if top >= 0 && top < yTop {
			yTop = top
		}
		if bottom > yBottom {
			yBottom = bottom
		}
	}
	// 检测左侧短刻度线并聚类。
	rows := clusterRows(tickRowsY(img, axisX, yTop, yBottom))
	if len(rows) < 2 {
		g.Failures = append(g.Failures, chart.Failure{
			Code: "axis_y_ticks_missing", Stage: "extract",
			Message: "y 轴刻度线数量不足，无法建立坐标映射",
			Detail:  fmt.Sprintf("axisX=%d tickClusters=%d", axisX, len(rows)),
		})
		g.AxisLine = chart.Rect{MinX: axisX, MinY: yTop, MaxX: axisX + 2, MaxY: yBottom + 1}
		return g
	}
	g.Detected = true
	g.AxisLine = chart.Rect{MinX: axisX, MinY: yTop, MaxX: axisX + 2, MaxY: yBottom + 1}
	g.Plot = chart.Rect{MinX: axisX, MinY: yTop, MaxX: w, MaxY: yBottom + 1}

	for _, py := range rows {
		band := image.Rect(0, py-12, axisX-tickWindow+2, py+12)
		dec := font.DecodeBand(img, band)
		tg := TickGeom{Pixel: py, Label: dec.Text, OCRConf: dec.Confidence, Band: toChartRect(band)}
		if v, err := strconv.ParseFloat(strings.TrimSpace(dec.Text), 64); err == nil && dec.Confidence >= 0.8 {
			tg.Value = v
			tg.DecodeOK = true
		} else {
			g.Failures = append(g.Failures, chart.Failure{
				Code: "tick_y_label_decode_failed", Stage: "extract",
				Message: "y 轴刻度标签无法可靠解码，该刻度不参与精确映射",
				Detail:  fmt.Sprintf("pixelY=%d decoded=%q confidence=%.2f scale=%d", py, dec.Text, dec.Confidence, dec.Scale),
			})
		}
		g.Ticks = append(g.Ticks, tg)
	}
	if m, ok := fitValueMapping(g.Ticks); ok {
		g.Mapping = m
	} else {
		g.Detected = false
		g.Failures = append(g.Failures, chart.Failure{
			Code: "axis_y_mapping_failed", Stage: "extract",
			Message: "可用 y 刻度少于 2 个，无法拟合像素到数值的映射",
			Detail:  fmt.Sprintf("decodedTicks=%d", countDecoded(g.Ticks)),
		})
	}
	return g
}

func tickRowsY(img *image.RGBA, axisX, yTop, yBottom int) []int {
	var rows []int
	for y := yTop; y <= yBottom; y++ {
		cnt := 0
		for x := axisX - tickWindow; x < axisX; x++ {
			if darkAt(img, x, y) {
				cnt++
			}
		}
		if cnt >= 4 {
			rows = append(rows, y)
		}
	}
	return rows
}

// detectXAxis 检测底部 x 轴线、刻度与类目标签。
func detectXAxis(img *image.RGBA, yRef int) AxisGeom {
	g := AxisGeom{}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	minRun := int(float64(w) * 0.30)
	bestY, bestLen := -1, 0
	for y := 0; y < h; y++ {
		length, _, _ := longestHorizontalRun(img, y)
		if length > bestLen {
			bestLen, bestY = length, y
		}
	}
	if bestY < 0 || bestLen < minRun {
		g.Failures = append(g.Failures, chart.Failure{
			Code: "axis_x_not_found", Stage: "extract",
			Message: "未检测到足够长的横向 x 轴线，类目坐标读取失败",
			Detail:  fmt.Sprintf("bestRow=%d longestRun=%d minRequired=%d image=%dx%d", bestY, bestLen, minRun, w, h),
		})
		return g
	}
	axisY := bestY
	xLeft, xRight := w, -1
	for y := axisY; y <= axisY+1 && y < h; y++ {
		_, left, right := longestHorizontalRun(img, y)
		if left >= 0 && left < xLeft {
			xLeft = left
		}
		if right > xRight {
			xRight = right
		}
	}
	cols := tickColsX(img, axisY, xLeft, xRight)
	clusters := clusterCols(cols)
	if len(clusters) < 2 {
		g.Failures = append(g.Failures, chart.Failure{
			Code: "axis_x_ticks_missing", Stage: "extract",
			Message: "x 轴刻度线数量不足，无法定位类目点位",
			Detail:  fmt.Sprintf("axisY=%d tickClusters=%d", axisY, len(clusters)),
		})
		g.AxisLine = chart.Rect{MinX: xLeft, MinY: axisY, MaxX: xRight + 1, MaxY: axisY + 2}
		return g
	}
	g.Detected = true
	g.AxisLine = chart.Rect{MinX: xLeft, MinY: axisY, MaxX: xRight + 1, MaxY: axisY + 2}
	g.Plot = chart.Rect{MinX: xLeft, MinY: 0, MaxX: xRight + 1, MaxY: axisY + 1}

	for i, cx := range clusters {
		band := image.Rect(cx-30, axisY+12, cx+30, axisY+42)
		dec := font.DecodeBand(img, band)
		tg := TickGeom{Pixel: cx, Label: strings.TrimSpace(dec.Text), OCRConf: dec.Confidence, Band: toChartRect(band)}
		if tg.Label != "" && dec.Confidence >= 0.8 {
			tg.Category = tg.Label
			tg.DecodeOK = true
		} else {
			tg.Category = fmt.Sprintf("C%d", i+1)
			g.Failures = append(g.Failures, chart.Failure{
				Code: "tick_x_label_decode_failed", Stage: "extract",
				Message: "x 轴类目标签解码失败，使用顺序占位类目",
				Detail:  fmt.Sprintf("pixelX=%d decoded=%q confidence=%.2f", cx, dec.Text, dec.Confidence),
			})
		}
		g.Ticks = append(g.Ticks, tg)
	}
	return g
}

func tickColsX(img *image.RGBA, axisY, xLeft, xRight int) []int {
	var cols []int
	for x := xLeft; x <= xRight; x++ {
		cnt := 0
		for y := axisY + 2; y < axisY+2+tickWindow; y++ {
			if darkAt(img, x, y) {
				cnt++
			}
		}
		if cnt >= 4 {
			cols = append(cols, x)
		}
	}
	return cols
}

// clusterRows 把相邻（间隔≤2）的行号聚类，返回每簇中心。
func clusterRows(rows []int) []int {
	if len(rows) == 0 {
		return nil
	}
	var centers []int
	start, prev := rows[0], rows[0]
	flush := func() { centers = append(centers, (start+prev)/2) }
	for _, r := range rows[1:] {
		if r-prev <= 3 {
			prev = r
			continue
		}
		flush()
		start, prev = r, r
	}
	flush()
	sort.Ints(centers)
	return centers
}

func clusterCols(cols []int) []int { return clusterRows(cols) }

func countDecoded(ticks []TickGeom) int {
	n := 0
	for _, t := range ticks {
		if t.DecodeOK {
			n++
		}
	}
	return n
}

// fitValueMapping 用解码成功的刻度做最小二乘线性拟合 value = slope*pixel + intercept。
func fitValueMapping(ticks []TickGeom) (Mapping, bool) {
	var pts []struct{ p, v float64 }
	for _, t := range ticks {
		if t.DecodeOK {
			pts = append(pts, struct{ p, v float64 }{float64(t.Pixel), t.Value})
		}
	}
	if len(pts) < 2 {
		return Mapping{}, false
	}
	n := float64(len(pts))
	var sx, sy, sxx, sxy float64
	for _, pt := range pts {
		sx += pt.p
		sy += pt.v
		sxx += pt.p * pt.p
		sxy += pt.p * pt.v
	}
	denom := n*sxx - sx*sx
	if denom == 0 {
		return Mapping{}, false
	}
	slope := (n*sxy - sx*sy) / denom
	intercept := (sy - slope*sx) / n
	resid := 0.0
	for _, pt := range pts {
		r := pt.v - (slope*pt.p + intercept)
		if absF(r) > resid {
			resid = absF(r)
		}
	}
	byValue := append([]TickGeom(nil), ticks...)
	sort.Slice(byValue, func(i, j int) bool { return byValue[i].Value < byValue[j].Value })
	var steps, gaps []float64
	for i := 1; i < len(byValue); i++ {
		if byValue[i].DecodeOK && byValue[i-1].DecodeOK {
			steps = append(steps, byValue[i].Value-byValue[i-1].Value)
			gaps = append(gaps, float64(absInt(byValue[i].Pixel-byValue[i-1].Pixel)))
		}
	}
	m := Mapping{Slope: slope, Intercept: intercept, Residual: resid}
	if len(steps) > 0 {
		m.TickStep = medianF(steps)
		m.PxPerTick = medianF(gaps)
		if m.TickStep != 0 {
			m.PxPerUnit = m.PxPerTick / m.TickStep
		}
	}
	return m, true
}

func medianF(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	sorted := append([]float64(nil), vals...)
	sort.Float64s(sorted)
	return sorted[len(sorted)/2]
}

func absF(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func toChartRect(r image.Rectangle) chart.Rect {
	return chart.Rect{MinX: r.Min.X, MinY: r.Min.Y, MaxX: r.Max.X, MaxY: r.Max.Y}
}
