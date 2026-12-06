// Package extract 只做一件事：从截图像素中提取坐标层信息——
// 轴范围（刻度位置 + 标签解码）、图例（色块 + 名称）、柱体/点位几何与原图区域。
// 它不产生数值结论；坐标读取失败时通过 Failures 明确上报。
package extract

import (
	"image"

	"github.com/lsafjasf/20261207/internal/chart"
)

// Extraction 是一次纯像素提取的结果。
type Extraction struct {
	Width     int
	Height    int
	YAxis     AxisGeom
	XAxis     AxisGeom
	Legend    []LegendGeom
	BarHits   []Hit
	PointHits []Hit
	Regions   []chart.Region
	Failures  []chart.Failure
	OK        bool
}

// Extract 对一张 RGBA 截图执行完整提取，任何子步骤失败都收集为 Failure 而不是 panic。
func Extract(img *image.RGBA) *Extraction {
	ex := &Extraction{Width: img.Bounds().Dx(), Height: img.Bounds().Dy()}

	ex.YAxis = detectYAxis(img)
	ex.XAxis = detectXAxis(img, 0)
	ex.Failures = append(ex.Failures, ex.YAxis.Failures...)
	ex.Failures = append(ex.Failures, ex.XAxis.Failures...)

	legendBand := image.Rect(0, 0, ex.Width, 110)
	if ex.YAxis.Detected && ex.YAxis.Plot.MinY > 0 {
		legendBand = image.Rect(0, 0, ex.Width, ex.YAxis.Plot.MinY)
	}
	var legendFailures []chart.Failure
	ex.Legend, legendFailures = detectLegend(img, legendBand)
	ex.Failures = append(ex.Failures, legendFailures...)
	if len(ex.Legend) == 0 {
		ex.Failures = append(ex.Failures, chart.Failure{
			Code: "legend_not_found", Stage: "extract",
			Message: "未检测到图例色块，系列身份无法从图像确定",
			Detail:  "legend band has no saturated swatch components",
		})
	}

	if ex.YAxis.Detected {
		ex.BarHits = detectBarHits(img, ex.YAxis, ex.Legend)
	}
	// 柱状图的柱体本身会落在类目刻度上，不能再把柱体误判为折线点；
	// 仅当没有检测到柱体时才按折线标记点提取。
	if len(ex.BarHits) == 0 && ex.YAxis.Detected && ex.XAxis.Detected {
		ex.PointHits = detectPointHits(img, ex.YAxis, ex.XAxis, ex.Legend)
	}

	ex.Regions = buildRegions(ex)
	ex.OK = ex.YAxis.Detected && ex.XAxis.Detected && len(ex.YAxis.Ticks) >= 2 && len(ex.Legend) >= 1
	return ex
}

func buildRegions(ex *Extraction) []chart.Region {
	var regions []chart.Region
	add := func(r chart.Region) { regions = append(regions, r) }

	if ex.YAxis.Detected {
		add(chart.Region{ID: "region-plot-area", Kind: "plot_area", Rect: ex.YAxis.Plot,
			DetectedBy: "pixel-projection", Confidence: 0.95})
		add(chart.Region{ID: "region-axis-y", Kind: "axis", Rect: ex.YAxis.AxisLine,
			Label: "y-axis", DetectedBy: "pixel-projection", Confidence: 0.95})
		for i, t := range ex.YAxis.Ticks {
			add(chart.Region{
				ID: "region-tick-y-" + itoa(i), Kind: "tick_y",
				Rect:  chart.Rect{MinX: ex.YAxis.AxisLine.MinX - tickWindow, MinY: t.Pixel - 2, MaxX: ex.YAxis.AxisLine.MinX + 2, MaxY: t.Pixel + 2},
				Label: t.Label, Color: "#23272f", DetectedBy: "pixel-projection+font-ocr",
				Confidence: t.OCRConf,
			})
		}
	}
	if ex.XAxis.Detected {
		add(chart.Region{ID: "region-axis-x", Kind: "axis", Rect: ex.XAxis.AxisLine,
			Label: "x-axis", DetectedBy: "pixel-projection", Confidence: 0.95})
		for i, t := range ex.XAxis.Ticks {
			add(chart.Region{
				ID: "region-tick-x-" + itoa(i), Kind: "tick_x",
				Rect:  chart.Rect{MinX: t.Pixel - 1, MinY: ex.XAxis.AxisLine.MaxY - 2, MaxX: t.Pixel + 3, MaxY: ex.XAxis.AxisLine.MaxY + tickWindow},
				Label: t.Category, DetectedBy: "pixel-projection+font-ocr", Confidence: t.OCRConf,
			})
		}
	}
	for i, lg := range ex.Legend {
		add(chart.Region{
			ID: "region-legend-" + itoa(i), Kind: "legend_swatch", Rect: lg.Swatch,
			Label: lg.Name, Color: lg.Hex, Series: lg.Name,
			DetectedBy: "color-component+font-ocr", Confidence: lg.TextConf,
		})
	}
	for i, h := range ex.BarHits {
		add(chart.Region{
			ID: "region-bar-" + itoa(i), Kind: "bar", Rect: h.Rect, Color: h.Hex,
			DetectedBy: "color-component", Confidence: 0.9,
		})
	}
	for i, h := range ex.PointHits {
		add(chart.Region{
			ID: "region-point-" + itoa(i), Kind: "line_point",
			Rect:  chart.Rect{MinX: h.X - 6, MinY: h.Y - 6, MaxX: h.X + 7, MaxY: h.Y + 7},
			Color: h.Hex, DetectedBy: "color-component", Confidence: 0.9,
		})
	}
	return regions
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var buf [20]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	return string(buf[pos:])
}
