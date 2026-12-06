// Package conclude 依据读数报告生成解释文本（结论）与结构化主张。
// 结论只允许引用 Estimate 非空的读数；低分辨率量化主张标记 Precise=false，
// 阻断读数只生成失败说明，绝不产生数值主张。
package conclude

import (
	"fmt"
	"strings"
	"time"

	"github.com/lsafjasf/20261207/internal/chart"
)

// Meta 是结论绑定的截图版本元信息。
type Meta struct {
	ChartID   string
	VersionID string
	Title     string
	SHA256    string
	Author    string
}

// Build 生成一条绑定版本的解释文本（ID 确定性，重复生成走 upsert 修订）。
func Build(rep *chart.AnalysisReport, meta Meta, now time.Time) chart.Interpretation {
	if now.IsZero() {
		now = time.Now()
	}
	author := meta.Author
	if author == "" {
		author = "chartread-service"
	}
	shortSHA := meta.SHA256
	if len(shortSHA) > 12 {
		shortSHA = shortSHA[:12]
	}

	interp := chart.Interpretation{
		ID:        "int-" + meta.VersionID + "-summary",
		VersionID: meta.VersionID,
		ChartID:   meta.ChartID,
		Author:    author,
		Status:    "valid",
		CreatedAt: now,
		UpdatedAt: now,
	}

	usable := 0
	blocked := 0
	for _, r := range rep.Readings {
		if r.Estimate != nil {
			usable++
		} else {
			blocked++
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "【图表结论】《%s》截图版本 %s", meta.Title, meta.VersionID)
	if shortSHA != "" {
		fmt.Fprintf(&b, "（sha256:%s）", shortSHA)
	}
	b.WriteString("。\n")

	if usable == 0 {
		interp.Kind = "failure"
		b.WriteString("本次截图的坐标轴/点位坐标未能可靠读取，依据“坐标读取失败不得输出精确数值”的纪律，")
		b.WriteString("本结论不包含任何读数数值。失败详情：")
		codes := uniqueFailureMessages(rep)
		if len(codes) == 0 {
			b.WriteString("分析报告未产生可用读数。")
		} else {
			for i, msg := range codes {
				fmt.Fprintf(&b, "%d) %s；", i+1, msg)
			}
		}
		b.WriteString("\n建议：重新提供轴区域完整、刻度清晰的原图，或在该版本上提交人工轴校准后重新分析。")
		interp.Text = b.String()
		return interp
	}

	interp.Kind = "summary"
	b.WriteString("读数明细（均为坐标映射得到的视觉估算，不等于图表源数据）：\n")
	hasQuantized := false
	for _, r := range rep.Readings {
		writeReadingLine(&b, r)
		if r.Estimate != nil {
			interp.BasisReadingIDs = append(interp.BasisReadingIDs, r.ID)
			interp.Claims = append(interp.Claims, toClaim(r))
			if r.Estimate.Quantized {
				hasQuantized = true
			}
		}
	}

	b.WriteString("\n要点：")
	b.WriteString(highlights(rep))
	if blocked > 0 {
		fmt.Fprintf(&b, "另有 %d 个点位坐标读取失败，已按规则保留失败详情且未给出数值。", blocked)
	}
	b.WriteString("\n置信度与失败详情见分析报告；所有数值均为截图坐标的视觉估算。")
	if hasQuantized {
		b.WriteString("其中低分辨率刻度读数已按刻度粒度取整并标记低置信度，不应作为精确数值引用。")
	}
	interp.Text = b.String()
	return interp
}

func writeReadingLine(b *strings.Builder, r chart.Reading) {
	prefix := fmt.Sprintf("· %s / %s：", r.Series, r.Category)
	if r.Estimate == nil {
		msg := "坐标读取失败"
		if len(r.Failures) > 0 {
			msg = r.Failures[0].Message
		}
		fmt.Fprintf(b, "%s%s，未输出数值。\n", prefix, msg)
		return
	}
	e := r.Estimate
	val := formatValue(e.Value, e.Decimals)
	switch r.Status {
	case chart.StatusQuantizedLowRes:
		fmt.Fprintf(b, "%s约 %s（低分辨率刻度，按 %s 粒度取整；区间 [%s, %s]；置信度低，非精确值）。\n",
			prefix, val, formatValue(e.Quantum, 0), formatValue(e.IntervalLo, 0), formatValue(e.IntervalHi, 0))
	case chart.StatusManualCorrected:
		fmt.Fprintf(b, "%s%s（人工校准修正值；原视觉估算 %s；置信度高）。\n",
			prefix, val, formatValue(e.RawValue, 1))
	default:
		level := confidenceCN(r.Confidence.Level)
		fmt.Fprintf(b, "%s%s（视觉估算，置信度%s %.2f；不确定区间 [%s, %s]）。\n",
			prefix, val, level, r.Confidence.Score,
			formatValue(e.IntervalLo, e.Decimals), formatValue(e.IntervalHi, e.Decimals))
	}
}

func toClaim(r chart.Reading) chart.Claim {
	e := r.Estimate
	precise := !e.Quantized && r.Status != chart.StatusBlocked
	note := ""
	if e.Quantized {
		note = "低分辨率刻度量化值"
	}
	if r.Status == chart.StatusManualCorrected {
		note = "人工修正"
	}
	return chart.Claim{
		ID:         "claim-" + r.ID,
		ReadingID:  r.ID,
		Series:     r.Series,
		Category:   r.Category,
		Value:      e.Value,
		Decimals:   e.Decimals,
		Precise:    precise,
		Confidence: r.Confidence.Level,
		Provenance: e.Provenance,
		Note:       note,
	}
}

// highlights 为每个系列给出最高类目，生成可扫描的结论要点。
func highlights(rep *chart.AnalysisReport) string {
	type best struct {
		series, category string
		value            float64
		decimals         int
		quantized        bool
		level            chart.ConfidenceLevel
	}
	bySeries := map[string]*best{}
	var order []string
	for _, r := range rep.Readings {
		if r.Estimate == nil {
			continue
		}
		cur, ok := bySeries[r.Series]
		if !ok {
			cur = &best{series: r.Series}
			bySeries[r.Series] = cur
			order = append(order, r.Series)
		}
		if r.Estimate.Value > cur.value || cur.category == "" {
			cur.category = r.Category
			cur.value = r.Estimate.Value
			cur.decimals = r.Estimate.Decimals
			cur.quantized = r.Estimate.Quantized
			cur.level = r.Confidence.Level
		}
	}
	var parts []string
	for _, name := range order {
		b := bySeries[name]
		tag := "视觉估算"
		if b.quantized {
			tag = "低分辨率量化估算"
		}
		parts = append(parts, fmt.Sprintf("%s最高读数出现在 %s，约 %s（%s，置信度%s）",
			name, b.category, formatValue(b.value, b.decimals), tag, confidenceCN(b.level)))
	}
	return strings.Join(parts, "；") + "。"
}

func uniqueFailureMessages(rep *chart.AnalysisReport) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range rep.Failures {
		if f.Message == "" || seen[f.Message] {
			continue
		}
		seen[f.Message] = true
		out = append(out, f.Message)
	}
	return out
}

func confidenceCN(level chart.ConfidenceLevel) string {
	switch level {
	case chart.ConfHigh:
		return "高"
	case chart.ConfMedium:
		return "中"
	case chart.ConfLow:
		return "低"
	case chart.ConfBlocked:
		return "阻断"
	default:
		return string(level)
	}
}

func formatValue(v float64, decimals int) string {
	if decimals <= 0 {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.*f", decimals, v)
}
