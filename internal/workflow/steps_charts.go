package workflow

import (
	"fmt"
	"math"
	"strings"

	"github.com/lsafjasf/20261207/internal/chart"
	"github.com/lsafjasf/20261207/internal/read"
	"github.com/lsafjasf/20261207/internal/service"
)

func isMultiple(v, step float64) bool {
	if step <= 0 {
		return false
	}
	mod := math.Mod(math.Abs(v), step)
	return mod < 1e-6 || step-mod < 1e-6
}

// stepLowResolutionBar 验证低分辨率刻度不得生成精确数值。
func (sc *scenario) stepLowResolutionBar() {
	v, err := sc.svc.RegisterMock("bar-low")
	sc.check("bar-low 低分辨率柱状图登记", err == nil && v.ID == "cv-bar-low-res-v1", errText(err))
	rep, err := sc.svc.AnalyzeVersion(v.ID)
	if err != nil || rep == nil {
		sc.check("bar-low 分析", false, errText(err))
		return
	}
	sc.vLow, sc.rLow = v, rep
	sc.check("bar-low 轴几何仍可提取并判定低分辨率",
		rep.ExtractOK && rep.YAxis != nil && rep.YAxis.LowResTicks && rep.YAxis.TickStep == 20,
		fmt.Sprintf("extract=%v lowRes=%v step=%v pxPerUnit=%.2f", rep.ExtractOK, rep.YAxis.LowResTicks, rep.YAxis.TickStep, rep.YAxis.PxPerUnit))

	quantOK, lowConf, gridOK := true, true, true
	for _, r := range rep.Readings {
		if r.Status != chart.StatusQuantizedLowRes || r.Estimate == nil || !r.Estimate.Quantized || r.Estimate.Decimals != 0 {
			quantOK = false
		}
		if r.Confidence.Level != chart.ConfLow || r.Confidence.Score > 0.45 {
			lowConf = false
		}
		if r.Estimate == nil || !isMultiple(r.Estimate.Value, rep.YAxis.TickStep) {
			gridOK = false
		}
	}
	sc.check("bar-low 8 条读数全部量化为刻度网格且状态正确", len(rep.Readings) == 8 && quantOK, "status=quantized_low_res, quantized=true, decimals=0")
	sc.check("bar-low 置信度全部封顶 low(≤0.45)", lowConf, fmt.Sprintf("summary=%+v", rep.Summary))
	sc.check("bar-low 报告值均为刻度步长 20 的整数倍（无小数精确值）", gridOK, "all values multiple of tickStep=20")

	spec, _ := sc.svc.Mock.Get("bar-low")
	rows := reconcile(rep, spec, rep.YAxis.TickStep/2+4, v.ID)
	sc.accuracy = append(sc.accuracy, rows...)
	sc.check("bar-low 量化读数与真值偏差在半个刻度+容差内",
		len(rows) == 8 && maxAbsError(rows) <= rep.YAxis.TickStep/2+4,
		fmt.Sprintf("maxAbsErr=%.2f tol=%.1f", maxAbsError(rows), rep.YAxis.TickStep/2+4))

	cLow, err := sc.svc.CreateInterpretation(service.InterpretationRequest{VersionID: v.ID, Author: "demo-analyst"})
	if err != nil {
		sc.check("bar-low 结论生成", false, errText(err))
		return
	}
	sc.cLow = cLow
	claimsNonPrecise := len(cLow.Claims) == 8
	for _, cl := range cLow.Claims {
		if cl.Precise {
			claimsNonPrecise = false
		}
	}
	sc.check("bar-low 结论 8 条主张全部标记非精确", claimsNonPrecise, fmt.Sprintf("claims=%d", len(cLow.Claims)))
	sc.check("bar-low 结论文本含低分辨率警告且无小数数值",
		strings.Contains(cLow.Text, "低分辨率刻度") && strings.Contains(cLow.Text, "置信度低") && !decimalRE.MatchString(cLow.Text),
		"no \\\\d+\\\\.\\\\d+ in text")
}

// stepLowResolutionLine 验证低分辨率折线图同样量化。
func (sc *scenario) stepLowResolutionLine() {
	v, err := sc.svc.RegisterMock("line-low")
	sc.check("line-low 低分辨率折线图登记", err == nil && v.ID == "cv-monthly-trend-low-v1", errText(err))
	rep, err := sc.svc.AnalyzeVersion(v.ID)
	if err != nil || rep == nil {
		sc.check("line-low 分析", false, errText(err))
		return
	}
	sc.vLL, sc.rLL = v, rep
	pointsOK, quantOK := true, true
	for _, r := range rep.Readings {
		if r.Point == nil || r.Coordinate == nil {
			pointsOK = false
		}
		if r.Status != chart.StatusQuantizedLowRes || r.Estimate == nil || !r.Estimate.Quantized ||
			r.Confidence.Level != chart.ConfLow || !isMultiple(r.Estimate.Value, rep.YAxis.TickStep) {
			quantOK = false
		}
	}
	sc.check("line-low 12 个折线点位均有像素坐标", len(rep.Readings) == 12 && pointsOK, "6 categories × 2 series")
	sc.check("line-low 12 条读数全部低置信量化到刻度网格", quantOK, fmt.Sprintf("summary=%+v", rep.Summary))

	spec, _ := sc.svc.Mock.Get("line-low")
	rows := reconcile(rep, spec, rep.YAxis.TickStep/2+4, v.ID)
	sc.accuracy = append(sc.accuracy, rows...)
	sc.check("line-low 量化读数核对通过", len(rows) == 12 && maxAbsError(rows) <= rep.YAxis.TickStep/2+4,
		fmt.Sprintf("maxAbsErr=%.2f", maxAbsError(rows)))

	cLL, err := sc.svc.CreateInterpretation(service.InterpretationRequest{VersionID: v.ID, Author: "demo-analyst"})
	sc.check("line-low 失败纪律措辞未误用：结论无小数精确值",
		err == nil && len(cLL.Claims) == 12 && !decimalRE.MatchString(cLL.Text),
		fmt.Sprintf("err=%v claims=%d", err, len(cLL.Claims)))
}

// stepBrokenScreenshot 验证坐标轴缺失时全部读数阻断且结论无数值。
func (sc *scenario) stepBrokenScreenshot() {
	v, err := sc.svc.RegisterMock("bar-broken")
	sc.check("bar-broken 裁剪截图登记", err == nil && v.ID == "cv-bar-broken-v1", errText(err))
	rep, err := sc.svc.AnalyzeVersion(v.ID)
	if err != nil || rep == nil {
		sc.check("bar-broken 分析执行（应返回失败详情而非报错）", false, errText(err))
		return
	}
	sc.vB, sc.rB = v, rep
	sc.check("bar-broken 提取判定失败并给出轴缺失详情",
		!rep.ExtractOK && hasCode(rep.Failures, "axis_y_not_found") && hasCode(rep.Failures, "axis_x_not_found"),
		fmt.Sprintf("extractOK=%v codes=%v", rep.ExtractOK, failureCodes(rep.Failures)))

	allBlocked := len(rep.Readings) == 8
	for _, r := range rep.Readings {
		if r.Status != chart.StatusBlocked || r.Estimate != nil || r.Confidence.Level != chart.ConfBlocked || r.Confidence.Score != 0 {
			allBlocked = false
		}
		if !hasCode(r.Failures, "axis_coordinate_unavailable") {
			allBlocked = false
		}
	}
	sc.check("bar-broken 8 个预期槽位全部 blocked、Estimate=null、置信度 blocked", allBlocked, "no precise values allowed")

	cB, err := sc.svc.CreateInterpretation(service.InterpretationRequest{VersionID: v.ID, Author: "demo-analyst"})
	if err != nil || cB == nil {
		sc.check("bar-broken 失败结论生成", false, errText(err))
		return
	}
	sc.cB = cB
	sc.check("bar-broken 结论为 failure 且零数值主张",
		cB.Kind == "failure" && len(cB.Claims) == 0 && len(cB.BasisReadingIDs) == 0,
		fmt.Sprintf("kind=%s claims=%d", cB.Kind, len(cB.Claims)))
	sc.check("bar-broken 结论文本声明不含数值且无小数数字",
		strings.Contains(cB.Text, "不包含任何读数数值") && !decimalRE.MatchString(cB.Text),
		cB.Text[:minLen(120, len(cB.Text))])
}

// stepOccludedPoint 验证单个点位坐标失败只阻断该点，其余正常。
func (sc *scenario) stepOccludedPoint() {
	v, err := sc.svc.RegisterMock("bar-occluded")
	sc.check("bar-occluded 遮挡截图登记", err == nil && v.ID == "cv-bar-occluded-v1", errText(err))
	rep, err := sc.svc.AnalyzeVersion(v.ID)
	if err != nil || rep == nil {
		sc.check("bar-occluded 分析", false, errText(err))
		return
	}
	sc.vO, sc.rO = v, rep
	rid := read.ReadingID(v.ID, "REVENUE", "Q3")
	target := findReading(rep, rid)
	sc.check("occluded Q3 REVENUE 点位读取失败且无估算值",
		rep.ExtractOK && rep.Summary.ReadingsBlocked == 1 && target != nil &&
			target.Status == chart.StatusBlocked && target.Estimate == nil &&
			hasCode(target.Failures, "point_coordinate_not_found"),
		fmt.Sprintf("blocked=%d target=%v", rep.Summary.ReadingsBlocked, target != nil))
	othersOK := rep.Summary.ReadingsOK == 7 && rep.Summary.ConfHigh == 7
	sc.check("其余 7 个柱体读数保持高置信可用", othersOK, fmt.Sprintf("summary=%+v", rep.Summary))

	cO, err := sc.svc.CreateInterpretation(service.InterpretationRequest{VersionID: v.ID, Author: "demo-analyst"})
	if err != nil || cO == nil {
		sc.check("bar-occluded 结论生成", false, errText(err))
		return
	}
	sc.cO = cO
	noBlockedClaim := true
	for _, cl := range cO.Claims {
		if cl.ReadingID == rid {
			noBlockedClaim = false
		}
	}
	sc.check("遮挡场景结论含 7 条主张且不含失败点位",
		cO.Kind == "summary" && len(cO.Claims) == 7 && noBlockedClaim &&
			strings.Contains(cO.Text, "坐标读取失败"),
		fmt.Sprintf("claims=%d", len(cO.Claims)))
}

func failureCodes(fs []chart.Failure) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Code)
	}
	return out
}

func minLen(a, b int) int {
	if a < b {
		return a
	}
	return b
}
