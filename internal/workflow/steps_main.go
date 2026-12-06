package workflow

import (
	"fmt"
	"os"
	"strings"

	"github.com/lsafjasf/20261207/internal/chart"
	"github.com/lsafjasf/20261207/internal/read"
	"github.com/lsafjasf/20261207/internal/service"
)

// stepBarHighBaseline 验证高清柱状图：轴范围、图例、点位、置信度与真值核对。
func (sc *scenario) stepBarHighBaseline() {
	v, err := sc.svc.RegisterMock("bar-high")
	sc.check("bar-high 版本登记且哈希/尺寸完整",
		err == nil && v.ID == "cv-bar-quarterly-v1" && v.ChartID == "bar-quarterly" &&
			len(v.SHA256) == 64 && v.Width == 960 && v.Height == 600,
		fmt.Sprintf("id=%s shaLen=%d err=%v", v.ID, len(v.SHA256), err))
	if _, statErr := os.Stat(v.ImagePath); statErr != nil {
		sc.check("bar-high 原始截图 PNG 落盘", false, v.ImagePath+" : "+statErr.Error())
	} else {
		sc.check("bar-high 原始截图 PNG 落盘", true, v.ImagePath)
	}

	rep, err := sc.svc.AnalyzeVersion(v.ID)
	if err != nil || rep == nil {
		sc.check("bar-high 分析执行", false, errText(err))
		return
	}
	sc.v1, sc.r1 = v, rep
	sc.check("bar-high 提取与读数全部成功且无失败",
		rep.ExtractOK && rep.ReadOK && len(rep.Failures) == 0,
		fmt.Sprintf("extractOK=%v readOK=%v failures=%d", rep.ExtractOK, rep.ReadOK, len(rep.Failures)))

	y := rep.YAxis
	sc.check("y 轴范围提取为 0..100、步长 20、6 个刻度",
		y != nil && y.Detected && y.Min == 0 && y.Max == 100 && y.TickStep == 20 && len(y.Ticks) == 6,
		fmt.Sprintf("min=%v max=%v step=%v ticks=%d", y.Min, y.Max, y.TickStep, len(y.Ticks)))

	xcats := make([]string, 0, len(rep.XAxis.Ticks))
	for _, t := range rep.XAxis.Ticks {
		xcats = append(xcats, t.Category)
	}
	sc.check("x 轴类目 OCR 为 Q1..Q4", equalStrings(xcats, []string{"Q1", "Q2", "Q3", "Q4"}), fmt.Sprint(xcats))

	names, colors := map[string]bool{}, map[string]bool{}
	for _, lg := range rep.Legend {
		names[lg.Name] = true
		colors[strings.ToLower(lg.ColorHex)] = true
	}
	sc.check("图例名称与系列色块提取正确",
		names["REVENUE"] && names["COST"] && colors["#2563eb"] && colors["#f97316"],
		fmt.Sprintf("names=%v colors=%v", names, colors))

	sc.check("bar-high 共 8 条读数且全部可用",
		len(rep.Readings) == 8 && rep.Summary.ReadingsOK == 8 && rep.Summary.ReadingsBlocked == 0,
		fmt.Sprintf("total=%d ok=%d blocked=%d", rep.Summary.ReadingsTotal, rep.Summary.ReadingsOK, rep.Summary.ReadingsBlocked))
	allHigh, allLayers := true, true
	for _, r := range rep.Readings {
		if r.Confidence.Level != chart.ConfHigh || r.Confidence.Score < 0.8 {
			allHigh = false
		}
		if r.Coordinate == nil || r.Estimate == nil || r.Layer != "visual_estimate" {
			allLayers = false
		}
	}
	sc.check("高清读数均为高置信且坐标/估算分层齐备", allHigh && allLayers, "score≥0.8, coordinate+estimate present")

	spec, _ := sc.svc.Mock.Get("bar-high")
	rows := reconcile(rep, spec, 1.0, v.ID)
	sc.accuracy = append(sc.accuracy, rows...)
	sc.check("高清柱状读数对照地面真值误差 ≤ 1.0",
		len(rows) == 8 && maxAbsError(rows) <= 1.0, fmt.Sprintf("rows=%d maxAbsErr=%.2f", len(rows), maxAbsError(rows)))

	regions := sc.svc.Store.ListRegions(v.ID)
	kinds := map[string]int{}
	for _, rg := range regions {
		kinds[rg.Kind]++
	}
	sc.check("原图区域按版本保存（plot/axis/tick/legend/bar）",
		len(regions) >= 20 && kinds["plot_area"] == 1 && kinds["bar"] == 8 && kinds["legend_swatch"] == 2 && kinds["tick_y"] == 6,
		fmt.Sprintf("regions=%d kinds=%v", len(regions), kinds))
}

// stepCalibrationAndCorrection 验证人工轴校准、被拒校准与单读数人工修正。
func (sc *scenario) stepCalibrationAndCorrection() {
	if sc.r1 == nil {
		sc.check("人工校准前置报告存在", false, "missing bar-high report")
		return
	}
	var py0, py100 int
	for _, t := range sc.r1.YAxis.Ticks {
		switch t.Value {
		case 0:
			py0 = t.Pixel
		case 100:
			py100 = t.Pixel
		}
	}
	cal, err := sc.svc.SubmitAxisCalibration(service.AxisCalibrationRequest{
		VersionID: sc.v1.ID, Axis: "y", Operator: "lin-calibrator",
		Reason: "人工核对 y 轴 0 与 100 刻度的像素位置",
		Points: []chart.CalibPoint{{Pixel: py0, Value: 0}, {Pixel: py100, Value: 100}},
	})
	sc.check("人工轴校准两点拟合并激活",
		err == nil && cal != nil && cal.Status == "active" && cal.ResidualMax < 0.01 && cal.Slope < 0,
		fmt.Sprintf("py0=%d py100=%d status=%s resid=%.4f slope=%.5f err=%v", py0, py100, cal.Status, cal.ResidualMax, cal.Slope, err))

	repC, err := sc.svc.AnalyzeVersion(sc.v1.ID)
	sc.check("校准后报告切换为 manual_calibration 映射",
		err == nil && repC.YAxis.MappingSource == "manual_calibration" && repC.CalibrationID == cal.ID,
		fmt.Sprintf("source=%s calID=%s err=%v", repC.YAxis.MappingSource, repC.CalibrationID, err))

	spec, _ := sc.svc.Mock.Get("bar-high")
	rows := reconcile(repC, spec, 1.0, sc.v1.ID)
	sc.accuracy = append(sc.accuracy, rows...)
	sc.check("校准后读数对照真值误差仍 ≤ 1.0", maxAbsError(rows) <= 1.0, fmt.Sprintf("maxAbsErr=%.2f", maxAbsError(rows)))

	bad, err := sc.svc.SubmitAxisCalibration(service.AxisCalibrationRequest{
		VersionID: sc.v1.ID, Axis: "y", Operator: "lin-calibrator",
		Reason: "故意提交不共线点验证失败详情",
		Points: []chart.CalibPoint{{Pixel: 100, Value: 0}, {Pixel: 200, Value: 100}, {Pixel: 300, Value: 30}},
	})
	sc.check("非共线人工校准被拒绝且带失败详情",
		err == nil && bad != nil && bad.Status == "rejected" && hasCode(bad.Failures, "calibration_points_non_collinear"),
		fmt.Sprintf("status=%s failures=%d", bad.Status, len(bad.Failures)))

	repAfterBad, err := sc.svc.AnalyzeVersion(sc.v1.ID)
	sc.check("被拒校准不覆盖生效的良好校准",
		err == nil && repAfterBad.YAxis.MappingSource == "manual_calibration" && repAfterBad.CalibrationID == cal.ID,
		fmt.Sprintf("source=%s calID=%s", repAfterBad.YAxis.MappingSource, repAfterBad.CalibrationID))

	rid := read.ReadingID(sc.v1.ID, "REVENUE", "Q1")
	corr, repF, err := sc.svc.CorrectReading(sc.v1.ID, rid, 62, "analyst-lin", "对照源数据表人工复核 Q1 REVENUE 为 62")
	sc.check("人工读数修正留档并触发重算", err == nil && corr != nil && corr.Status == "active" && repF != nil, errText(err))
	rr := findReading(repF, rid)
	sc.check("修正读数标记 manual_corrected 且采用人工值",
		rr != nil && rr.Status == chart.StatusManualCorrected && rr.Estimate != nil &&
			rr.Estimate.Value == 62 && rr.Estimate.Provenance == "manual_correction" && rr.Confidence.Level == chart.ConfHigh,
		func() string {
			if rr == nil || rr.Estimate == nil {
				return "reading missing"
			}
			return fmt.Sprintf("status=%s value=%.1f prov=%s conf=%s", rr.Status, rr.Estimate.Value, rr.Estimate.Provenance, rr.Confidence.Level)
		}())
	sc.r1 = repF
}

// stepBaselineConclusion 生成并保存 v1 解释文本。
func (sc *scenario) stepBaselineConclusion() {
	c1, err := sc.svc.CreateInterpretation(service.InterpretationRequest{
		VersionID: sc.v1.ID, Author: "demo-analyst",
	})
	if err != nil || c1 == nil {
		sc.check("v1 解释文本生成", false, errText(err))
		return
	}
	sc.c1 = c1
	sc.check("v1 结论为 valid summary 且含 8 条主张",
		c1.Status == "valid" && c1.Kind == "summary" && c1.Revision >= 1 && len(c1.Claims) == 8 && len(c1.BasisReadingIDs) == 8,
		fmt.Sprintf("status=%s kind=%s revision=%d claims=%d", c1.Status, c1.Kind, c1.Revision, len(c1.Claims)))
	sc.check("v1 文本区分视觉估算并引用系列名",
		strings.Contains(c1.Text, "视觉估算") && strings.Contains(c1.Text, "REVENUE") && strings.Contains(c1.Text, "人工校准修正"),
		"text contains layer wording and correction note")
	allPrecise := true
	for _, cl := range c1.Claims {
		if !cl.Precise {
			allPrecise = false
		}
	}
	sc.check("高清/人工结论的 8 条主张均标记 precise", allPrecise, "all claims Precise=true")
	got, ok := sc.svc.Store.GetInterpretation(c1.ID)
	sc.check("解释文本按版本写入 interpretations.json", ok && got.Text == c1.Text && got.VersionID == sc.v1.ID, c1.ID)
}
