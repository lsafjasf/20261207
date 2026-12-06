package read

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/lsafjasf/20261207/internal/chart"
	"github.com/lsafjasf/20261207/internal/extract"
)

// ExpectedSeries 是服务从 mock 规格（或人工录入）给出的系列身份与颜色，
// 仅用于把像素命中关联到系列；数值一律来自坐标映射。
type ExpectedSeries struct {
	Name     string
	ColorHex string
}

// Options 控制一次读数构建。
type Options struct {
	VersionID   string
	ChartID     string
	Kind        string // bar | line
	Title       string
	Series      []ExpectedSeries
	Categories  []string
	Calibration *chart.Calibration  // 该版本生效的 y 轴人工校准
	Corrections []chart.Calibration // 该版本的人工读数修正
	Now         time.Time
}

// ReadingID 生成确定性读数 ID，人工修正记录用同一 ID 关联。
func ReadingID(versionID, series, category string) string {
	return fmt.Sprintf("rd-%s-%s-%s", versionID, slug(series), slug(category))
}

func slug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	out = strings.ReplaceAll(out, "--", "-")
	return out
}

// BuildReport 把提取结果转换为完整分析报告（读数 + 轴报告 + 区域 + 失败）。
func BuildReport(ex *extract.Extraction, opts Options) *chart.AnalysisReport {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	rep := &chart.AnalysisReport{
		ID:          "rpt-" + opts.VersionID,
		VersionID:   opts.VersionID,
		ChartID:     opts.ChartID,
		ChartKind:   opts.Kind,
		Title:       opts.Title,
		ImageWidth:  ex.Width,
		ImageHeight: ex.Height,
		AnalyzedAt:  now,
		Legend:      toLegendReports(ex.Legend),
		Regions:     ex.Regions,
		Failures:    append([]chart.Failure{}, ex.Failures...),
	}
	if opts.Calibration != nil && opts.Calibration.Status == "active" {
		rep.CalibrationID = opts.Calibration.ID
	}

	yReport := buildYAxis(ex.YAxis, opts.Calibration)
	xReport := buildXAxis(ex.XAxis)
	rep.YAxis = yReport
	rep.XAxis = xReport
	rep.ExtractOK = ex.OK

	series := opts.Series
	if len(series) == 0 {
		for _, lg := range ex.Legend {
			series = append(series, ExpectedSeries{Name: lg.Name, ColorHex: lg.Hex})
		}
	}
	categories := opts.Categories
	if len(categories) == 0 {
		for _, t := range ex.XAxis.Ticks {
			categories = append(categories, t.Category)
		}
	}

	ocrMapping := LinearMapping{
		Slope: ex.YAxis.Mapping.Slope, Intercept: ex.YAxis.Mapping.Intercept,
		TickStepV: ex.YAxis.Mapping.TickStep, PxPerTickV: ex.YAxis.Mapping.PxPerTick,
	}
	resolution := AssessResolution(ocrMapping)

	var eff MappingLike = ocrMapping
	manualAxis := opts.Calibration != nil && opts.Calibration.Status == "active" && opts.Calibration.Kind == "axis"
	if manualAxis {
		eff = LinearMapping{
			Slope: opts.Calibration.Slope, Intercept: opts.Calibration.Intercept,
			TickStepV: ex.YAxis.Mapping.TickStep, PxPerTickV: ex.YAxis.Mapping.PxPerTick,
		}
		yReport.MappingSource = "manual_calibration"
	}

	barSlots := assignBarHits(ex.BarHits, ex.XAxis.Ticks)
	pointSlots := assignPointHits(ex.PointHits)
	correctionByReading := map[string]chart.Calibration{}
	for _, c := range opts.Corrections {
		if c.Kind == "reading_correction" && c.Status == "active" {
			correctionByReading[c.ReadingID] = c
		}
	}

	readOK := true
	for _, ser := range series {
		for _, cat := range categories {
			rid := ReadingID(opts.VersionID, ser.Name, cat)
			reading := buildReading(rid, opts.VersionID, opts.Kind, ser.Name, cat, ser.ColorHex,
				ex, yReport.Detected, eff, resolution, barSlots, pointSlots, manualAxis, opts.Calibration)
			if reading.Status == chart.StatusBlocked {
				readOK = false
				rep.Failures = append(rep.Failures, reading.Failures...)
			}
			if corr, ok := correctionByReading[rid]; ok {
				applyCorrection(&reading, corr)
			}
			rep.Readings = append(rep.Readings, reading)
		}
	}
	rep.ReadOK = readOK && yReport.Detected
	rep.Summary = summarize(rep.Readings, len(rep.Failures))
	return rep
}

func toLegendReports(in []extract.LegendGeom) []chart.LegendEntry {
	out := make([]chart.LegendEntry, 0, len(in))
	for _, lg := range in {
		out = append(out, chart.LegendEntry{
			Name: lg.Name, ColorHex: lg.Hex, SwatchRect: lg.Swatch,
			TextConf: lg.TextConf, NameDecoded: lg.NameDecoded,
		})
	}
	return out
}

// slotKey 把颜色与类目序号组合为槽位键。
func slotKey(hex string, catIndex int) string { return hex + "#" + fmt.Sprint(catIndex) }

func assignBarHits(hits []extract.Hit, xticks []extract.TickGeom) map[string]extract.Hit {
	slots := map[string]extract.Hit{}
	for _, h := range hits {
		ci := nearestTickIndex(h.X, xticks)
		if ci < 0 {
			continue
		}
		key := slotKey(h.Hex, ci)
		if existing, ok := slots[key]; !ok || absInt(h.X-nearestTickPixel(xticks, ci)) < absInt(existing.X-nearestTickPixel(xticks, ci)) {
			slots[key] = h
		}
	}
	return slots
}

func assignPointHits(hits []extract.Hit) map[string]extract.Hit {
	slots := map[string]extract.Hit{}
	for _, h := range hits {
		// 折线点位在提取时已绑定到具体刻度 x，用 X 坐标反推类目序号由调用方处理；
		// 这里以 hex+X 为键，buildReading 再按类目刻度 x 匹配。
		slots[h.Hex+"#x"+fmt.Sprint(h.X)] = h
	}
	return slots
}

func nearestTickIndex(x int, ticks []extract.TickGeom) int {
	best, bestDist := -1, 1<<30
	for i, t := range ticks {
		d := absInt(x - t.Pixel)
		if d < bestDist {
			bestDist, best = d, i
		}
	}
	return best
}

func nearestTickPixel(ticks []extract.TickGeom, i int) int {
	if i >= 0 && i < len(ticks) {
		return ticks[i].Pixel
	}
	return 0
}

func buildReading(rid, versionID, kind, series, category, colorHex string,
	ex *extract.Extraction, axisDetected bool, eff MappingLike, res Resolution,
	barSlots map[string]extract.Hit, pointSlots map[string]extract.Hit,
	manualAxis bool, cal *chart.Calibration) chart.Reading {
	r := chart.Reading{
		ID: rid, VersionID: versionID, ChartKind: kind,
		Series: series, Category: category, Layer: "visual_estimate", Axis: "y",
		Confidence: chart.Confidence{Level: chart.ConfBlocked, Score: 0},
		Status:     chart.StatusBlocked,
	}

	var hit *extract.Hit
	catIndex := categoryIndex(ex.XAxis.Ticks, category)
	if kind == "line" {
		if catIndex >= 0 && catIndex < len(ex.XAxis.Ticks) {
			cx := ex.XAxis.Ticks[catIndex].Pixel
			if h, ok := pointSlots[colorHex+"#x"+fmt.Sprint(cx)]; ok {
				hit = &h
			}
		}
		if hit == nil { // 兜底：按最近 x 找
			for _, h := range ex.PointHits {
				if h.Hex != colorHex {
					continue
				}
				if catIndex >= 0 && absInt(h.X-ex.XAxis.Ticks[catIndex].Pixel) <= 4 {
					hh := h
					hit = &hh
					break
				}
			}
		}
	} else {
		if catIndex >= 0 {
			if h, ok := barSlots[slotKey(colorHex, catIndex)]; ok {
				hit = &h
			}
		}
		if hit == nil { // 颜色名可能与图例回退名不同：按颜色距离匹配
			for i := range ex.BarHits {
				h := ex.BarHits[i]
				if colorMatch(h.Hex, colorHex) && catIndex >= 0 &&
					nearestTickIndex(h.X, ex.XAxis.Ticks) == catIndex {
					hh := h
					hit = &hh
					break
				}
			}
		}
	}

	if !axisDetected || eff == nil {
		r.Failures = []chart.Failure{{
			Code: "axis_coordinate_unavailable", Stage: "read", ReadingID: rid,
			Message: "轴坐标读取失败，无法把像素位置换算为数值，按规则不输出精确读数",
			Detail:  fmt.Sprintf("series=%s category=%s yAxisDetected=%v", series, category, axisDetected),
		}}
		return r
	}
	if hit == nil {
		r.Failures = []chart.Failure{{
			Code: "point_coordinate_not_found", Stage: "read", ReadingID: rid,
			Message: "该点位/柱体坐标未检测到（可能被遮挡或超出裁剪区域），不输出精确数值",
			Detail:  fmt.Sprintf("series=%s category=%s kind=%s expectedColor=%s", series, category, kind, colorHex),
		}}
		return r
	}

	r.Coordinate = &hit.Rect
	if kind == "line" {
		r.Point = &chart.Point{X: hit.X, Y: hit.Y}
	}
	anchorY := float64(hit.Y)
	raw := eff.ValueAt(anchorY)
	est := &chart.Estimate{
		RawValue:   RoundDecimals(raw, 2),
		Unit:       "",
		Provenance: "pixel",
	}

	score, factors := scoreReading(ex.YAxis, res, hit.Pixels, manualAxis, cal)
	if res.LowRes {
		qv := RoundTo(raw, res.Quantum)
		est.Value = RoundDecimals(qv, 0)
		est.Quantum = res.Quantum
		est.Decimals = 0
		est.Quantized = true
		lo, hi := axisValueBounds(ex.YAxis.Ticks)
		est.IntervalLo = RoundDecimals(math.Max(lo, qv-res.Quantum/2), 0)
		est.IntervalHi = RoundDecimals(math.Min(hi, qv+res.Quantum/2), 0)
		r.Status = "quantized_low_res"
		score = math.Min(score, 0.42)
	} else {
		est.Value = RoundDecimals(RoundTo(raw, res.Quantum), res.Decimals)
		est.Quantum = res.Quantum
		est.Decimals = res.Decimals
		u := res.Uncertainty
		est.IntervalLo = RoundDecimals(raw-u, res.Decimals)
		est.IntervalHi = RoundDecimals(raw+u, res.Decimals)
		r.Status = "ok"
	}
	est.RawValue = RoundDecimals(raw, 2)
	r.Estimate = est
	r.Confidence = chart.Confidence{
		Level: LevelForScore(score, res.LowRes), Score: ClampScore(score), Factors: factors,
	}
	return r
}

func categoryIndex(ticks []extract.TickGeom, category string) int {
	for i, t := range ticks {
		if t.Category == category || t.Label == category {
			return i
		}
	}
	return -1
}

func colorMatch(a, b string) bool {
	return strings.EqualFold(strings.TrimPrefix(a, "#"), strings.TrimPrefix(b, "#"))
}

func applyCorrection(r *chart.Reading, c chart.Calibration) {
	if r.Estimate == nil {
		r.Estimate = &chart.Estimate{Provenance: "manual_correction"}
	}
	orig := r.Estimate.Value
	r.Estimate.Value = c.Corrected
	r.Estimate.Provenance = "manual_correction"
	r.Estimate.Quantized = false
	r.Estimate.Decimals = 0
	r.Estimate.Quantum = 1
	if r.Estimate.RawValue == 0 {
		r.Estimate.RawValue = orig
	}
	r.Status = "manual_corrected"
	r.Confidence = chart.Confidence{
		Level: chart.ConfHigh, Score: 0.96,
		Factors: []chart.ConfidenceFactor{{
			Code: "manual_reading_correction", Detail: "人工复核修正值已随校准记录留档", Impact: 0.4,
		}},
	}
}

func summarize(readings []chart.Reading, failureCount int) chart.ReportSummary {
	s := chart.ReportSummary{ReadingsTotal: len(readings), FailureCount: failureCount}
	for _, r := range readings {
		switch r.Status {
		case chart.StatusBlocked:
			s.ReadingsBlocked++
		case "quantized_low_res":
			s.ReadingsQuantized++
			s.ReadingsOK++
		default:
			s.ReadingsOK++
		}
		switch r.Confidence.Level {
		case chart.ConfHigh:
			s.ConfHigh++
		case chart.ConfMedium:
			s.ConfMedium++
		case chart.ConfLow:
			s.ConfLow++
		}
	}
	return s
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
