package read

import (
	"fmt"
	"math"

	"github.com/lsafjasf/20261207/internal/chart"
	"github.com/lsafjasf/20261207/internal/extract"
)

func buildYAxis(y extract.AxisGeom, cal *chart.Calibration) *chart.AxisReport {
	ar := &chart.AxisReport{Axis: "y", Detected: y.Detected, Failures: append([]chart.Failure{}, y.Failures...)}
	if y.AxisLine != (chart.Rect{}) {
		r := y.AxisLine
		ar.LineRect = &r
	}
	if y.Plot != (chart.Rect{}) {
		r := y.Plot
		ar.PlotRect = &r
	}
	for _, t := range y.Ticks {
		ar.Ticks = append(ar.Ticks, chart.TickInfo{
			Pixel: t.Pixel, Label: t.Label, Value: t.Value,
			OCRConf: t.OCRConf, DecodeOK: t.DecodeOK,
		})
	}
	if y.Detected {
		lo, hi := axisValueBounds(y.Ticks)
		ar.Min, ar.Max = lo, hi
		ar.TickStep = y.Mapping.TickStep
		ar.PxPerTick = y.Mapping.PxPerTick
		ar.PxPerUnit = y.Mapping.PxPerUnit
		ar.ValuePerPx = y.Mapping.Slope
		ar.Intercept = y.Mapping.Intercept
		ar.LinearResid = y.Mapping.Residual
		m := LinearMapping{Slope: y.Mapping.Slope, Intercept: y.Mapping.Intercept,
			TickStepV: y.Mapping.TickStep, PxPerTickV: y.Mapping.PxPerTick}
		ar.LowResTicks = AssessResolution(m).LowRes
		ar.MappingSource = "ocr_ticks"
	}
	if cal != nil && cal.Status == "active" && cal.Kind == "axis" {
		ar.MappingSource = "manual_calibration"
		ar.ValuePerPx = cal.Slope
		ar.Intercept = cal.Intercept
		ar.LinearResid = cal.ResidualMax
	}
	ar.Confidence = axisConfidence(y, cal)
	return ar
}

func buildXAxis(x extract.AxisGeom) *chart.AxisReport {
	ar := &chart.AxisReport{Axis: "x", Detected: x.Detected, Failures: append([]chart.Failure{}, x.Failures...)}
	if x.AxisLine != (chart.Rect{}) {
		r := x.AxisLine
		ar.LineRect = &r
	}
	if x.Plot != (chart.Rect{}) {
		r := x.Plot
		ar.PlotRect = &r
	}
	confSum := 0.0
	ok := 0
	for _, t := range x.Ticks {
		ar.Ticks = append(ar.Ticks, chart.TickInfo{
			Pixel: t.Pixel, Label: t.Label, Category: t.Category,
			OCRConf: t.OCRConf, DecodeOK: t.DecodeOK,
		})
		if t.DecodeOK {
			ok++
			confSum += t.OCRConf
		}
	}
	score := 0.3 + 0.12*float64(len(x.Ticks))
	if ok > 0 {
		score += 0.25 * (confSum / float64(ok))
	}
	if !x.Detected {
		ar.Confidence = chart.Confidence{Level: chart.ConfBlocked, Score: 0}
	} else {
		ar.Confidence = chart.Confidence{
			Level: LevelForScore(score, false), Score: ClampScore(score),
			Factors: []chart.ConfidenceFactor{{Code: "x_ticks", Detail: fmt.Sprintf("类目刻度 %d 个，解码成功 %d", len(x.Ticks), ok), Impact: 0.1}},
		}
	}
	return ar
}

func axisConfidence(y extract.AxisGeom, cal *chart.Calibration) chart.Confidence {
	if !y.Detected {
		return chart.Confidence{Level: chart.ConfBlocked, Score: 0, Factors: []chart.ConfidenceFactor{
			{Code: "axis_missing", Detail: "y 轴或刻度未能从像素中检出", Impact: -1},
		}}
	}
	decoded := 0
	ocrSum := 0.0
	for _, t := range y.Ticks {
		if t.DecodeOK {
			decoded++
			ocrSum += t.OCRConf
		}
	}
	score := 0.45
	var factors []chart.ConfidenceFactor
	switch {
	case decoded >= 5:
		score += 0.15
		factors = append(factors, chart.ConfidenceFactor{Code: "tick_count", Detail: fmt.Sprintf("解码刻度 %d 个（≥5）", decoded), Impact: 0.15})
	case decoded >= 3:
		score += 0.10
		factors = append(factors, chart.ConfidenceFactor{Code: "tick_count", Detail: fmt.Sprintf("解码刻度 %d 个", decoded), Impact: 0.1})
	default:
		score += 0.04
		factors = append(factors, chart.ConfidenceFactor{Code: "tick_count", Detail: fmt.Sprintf("解码刻度仅 %d 个", decoded), Impact: 0.04})
	}
	if decoded > 0 {
		meanOCR := ocrSum / float64(decoded)
		score += 0.2 * meanOCR
		factors = append(factors, chart.ConfidenceFactor{Code: "tick_ocr", Detail: fmt.Sprintf("刻度标签平均 OCR 置信度 %.2f", meanOCR), Impact: 0.2 * meanOCR})
	}
	if y.Mapping.TickStep > 0 {
		ratio := y.Mapping.Residual / y.Mapping.TickStep
		impact := -math.Min(0.2, ratio*0.5)
		score += impact
		factors = append(factors, chart.ConfidenceFactor{Code: "mapping_linearity", Detail: fmt.Sprintf("刻度拟合最大残差 %.2f 单位（步长 %.0f）", y.Mapping.Residual, y.Mapping.TickStep), Impact: impact})
	}
	m := LinearMapping{Slope: y.Mapping.Slope, Intercept: y.Mapping.Intercept, TickStepV: y.Mapping.TickStep, PxPerTickV: y.Mapping.PxPerTick}
	if AssessResolution(m).LowRes {
		score -= 0.25
		factors = append(factors, chart.ConfidenceFactor{Code: "low_resolution_ticks", Detail: fmt.Sprintf("每单位 %.2f px、刻度间距 %.0f px，触发低分辨率量化", y.Mapping.PxPerUnit, y.Mapping.PxPerTick), Impact: -0.25})
	} else {
		score += 0.08
		factors = append(factors, chart.ConfidenceFactor{Code: "pixel_density", Detail: fmt.Sprintf("每单位 %.2f px，像素密度充足", y.Mapping.PxPerUnit), Impact: 0.08})
	}
	if cal != nil && cal.Status == "active" && cal.Kind == "axis" {
		score += 0.07
		factors = append(factors, chart.ConfidenceFactor{Code: "manual_calibration", Detail: fmt.Sprintf("使用人工校准映射（残差 %.2f）", cal.ResidualMax), Impact: 0.07})
	}
	level := LevelForScore(score, AssessResolution(m).LowRes)
	if AssessResolution(m).LowRes {
		score = math.Min(score, 0.45)
	}
	return chart.Confidence{Level: level, Score: ClampScore(score), Factors: factors}
}

func scoreReading(y extract.AxisGeom, res Resolution, hitPixels int, manualAxis bool, cal *chart.Calibration) (float64, []chart.ConfidenceFactor) {
	decoded := 0
	ocrSum := 0.0
	for _, t := range y.Ticks {
		if t.DecodeOK {
			decoded++
			ocrSum += t.OCRConf
		}
	}
	score := 0.5
	var factors []chart.ConfidenceFactor
	if decoded >= 5 {
		score += 0.15
		factors = append(factors, chart.ConfidenceFactor{Code: "axis_ticks", Detail: fmt.Sprintf("轴上 %d 个可靠刻度", decoded), Impact: 0.15})
	} else if decoded >= 2 {
		score += 0.08
		factors = append(factors, chart.ConfidenceFactor{Code: "axis_ticks", Detail: fmt.Sprintf("轴上 %d 个可靠刻度", decoded), Impact: 0.08})
	}
	if decoded > 0 {
		meanOCR := ocrSum / float64(decoded)
		score += 0.18 * meanOCR
		factors = append(factors, chart.ConfidenceFactor{Code: "label_ocr", Detail: fmt.Sprintf("刻度 OCR 平均置信度 %.2f", meanOCR), Impact: 0.18 * meanOCR})
	}
	if y.Mapping.TickStep > 0 {
		ratio := y.Mapping.Residual / y.Mapping.TickStep
		impact := -math.Min(0.15, ratio*0.5)
		score += impact
	}
	if res.LowRes {
		score -= 0.3
		factors = append(factors, chart.ConfidenceFactor{
			Code: "low_resolution_ticks", Detail: fmt.Sprintf("低分辨率刻度：按 %.0f 单位粒度量化，不输出小数精确值", res.Quantum), Impact: -0.3,
		})
	} else {
		score += 0.08
		factors = append(factors, chart.ConfidenceFactor{Code: "pixel_density", Detail: fmt.Sprintf("像素密度 %.2f px/单位，定位误差约 %.2f 单位", res.PxPerUnit, res.Uncertainty), Impact: 0.08})
	}
	qualityMin := 40
	if hitPixels >= qualityMin {
		score += 0.05
		factors = append(factors, chart.ConfidenceFactor{Code: "component_quality", Detail: fmt.Sprintf("彩色像素 %d，几何分量稳定", hitPixels), Impact: 0.05})
	} else {
		score -= 0.1
		factors = append(factors, chart.ConfidenceFactor{Code: "weak_component", Detail: fmt.Sprintf("彩色像素仅 %d，点位分量偏弱", hitPixels), Impact: -0.1})
	}
	if manualAxis && cal != nil {
		score += 0.07
		factors = append(factors, chart.ConfidenceFactor{Code: "manual_axis_calibration", Detail: "轴映射经人工校准", Impact: 0.07})
	}
	return score, factors
}

func axisValueBounds(ticks []extract.TickGeom) (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, t := range ticks {
		if !t.DecodeOK {
			continue
		}
		if t.Value < lo {
			lo = t.Value
		}
		if t.Value > hi {
			hi = t.Value
		}
	}
	if math.IsInf(lo, 1) {
		return 0, 0
	}
	return lo, hi
}
