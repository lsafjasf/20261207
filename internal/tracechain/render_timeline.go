package tracechain

import (
	"fmt"
	"strings"
)

// RenderTimeline renders the replayable distributed timeline report
// (query-timeline.txt) from the rebuilt summary and anomaly evidence.
func RenderTimeline(s *Summary, a *AnomaliesDoc, ds *Dataset) string {
	var lines []string
	add := func(v string) { lines = append(lines, v) }

	add(bannerLine)
	add(" 分布式调用链时间线摘要 · Distributed Trace Timeline (replayable query)")
	add(" 工具 Tool: " + ToolName)
	add(fmt.Sprintf(" 数据集 Dataset: %s  version=%s  format=%d  seed=%d  outOfOrder=%t",
		ds.Meta.DatasetID, ds.Meta.Version, ds.Meta.Format, ds.Meta.Seed, ds.Meta.OutOfOrder))
	add(" 逻辑时钟基准 Base time: " + BaseTime + " (fixed, deterministic replay)")
	add(" 判定规则 Rules: 调用边仅来自显式 parentSpanId / retryOf；时间重叠=并发区间(非因果)；")
	add("            时间邻近仅作观测；缺失 Span 标注 uncertain，绝不按时间邻近推断调用。")
	add(bannerLine)

	c := s.Counts
	add(fmt.Sprintf(" 概览 Overview: records=%d fragments=%d spans=%d (merged duplicates=%d) | edges=%d (resolved=%d unresolved=%d) | retryChains=%d",
		c.Records, c.Fragments, c.Spans, c.DuplicateMergedRecords, c.Edges, c.ResolvedEdges, c.UnresolvedEdges, c.RetryChains))
	add(fmt.Sprintf("                 concurrencyIntervals=%d overlapObservations=%d proximityObservations=%d crossTrace=%d | missingSpans=%d uncertainties=%d issues=%d failedSpans=%d",
		c.ConcurrencyIntervals, c.OverlapObservations, c.ProximityObservations, c.CrossTraceObservations,
		c.MissingSpans, c.Uncertainties, c.Issues, c.FailedSpans))
	add(fmt.Sprintf(" 处理状态 Processing status preserved per record: normalized=%d processed=%d failed=%d",
		s.ProcessingStatusCounts["normalized"], s.ProcessingStatusCounts["processed"], s.ProcessingStatusCounts["failed"]))
	add("")

	for _, tr := range s.Traces {
		lines = append(lines, renderTraceSection(tr, s)...)
		add("")
	}

	lines = append(lines, renderGlobalSections(s, a)...)
	return strings.Join(lines, "\n") + "\n"
}

func renderTraceSection(tr *TraceSummary, s *Summary) []string {
	var lines []string
	add := func(v string) { lines = append(lines, v) }
	add(ruleLine)
	add(fmt.Sprintf(" TRACE %s  (raw trace id: %s)   spans=%d", tr.TraceID, tr.RawTraceID, tr.SpanCount))
	add(" 时间轴 Time axis: offsets in milliseconds from the earliest interval bound; bar width 60 cols; '!'=error  'R#'=retry attempt  '?'=declared target missing  'DUP'=merged duplicate")

	axisMs := int64(0)
	uncertainRoots := make(map[string]bool)
	for _, n := range tr.Tree {
		if n.Uncertain {
			uncertainRoots[n.Span.SpanID] = true
		}
	}
	for _, sp := range tr.Spans {
		if sp.hiClock > axisMs {
			axisMs = sp.hiClock
		}
	}
	for _, sp := range tr.Spans {
		add(renderBarLine(sp, axisMs, uncertainRoots[sp.SpanID]))
		if sp.DurationMs < 0 {
			add(renderClockSkewWarning(sp))
		}
	}

	add("  并发区间 CONCURRENCY INTERVALS (overlap observation only; NOT a call chain):")
	for _, ci := range tr.ConcurrencyIntervalIDs {
		if interval := findCI(s, ci); interval != nil {
			add(renderCILine(interval))
		}
	}

	add("  显式结构树 EXPLICIT PARENT TREE (edges from parentSpanId only; '?' marks unresolved target):")
	lines = append(lines, renderTreeNodes(tr.Tree, "  ")...)
	return lines
}

func findCI(s *Summary, id string) *ConcurrencyInterval {
	for _, ci := range s.ConcurrencyIntervals {
		if ci.ID == id {
			return ci
		}
	}
	return nil
}

func renderBarLine(sp *Span, axisMs int64, uncertainRoot bool) string {
	left := int(sp.loClock * 60 / axisMs)
	right := int(sp.hiClock * 60 / axisMs)
	if right > 59 {
		right = 59
	}
	width := right - left
	if width < 0 {
		width = 0
	}
	if left+width > 60 {
		width = 60 - left
	}
	bar := strings.Repeat(" ", left) + strings.Repeat("█", width) + strings.Repeat(" ", 60-left-width)
	marker := barMarker(sp, uncertainRoot)
	label := fmt.Sprintf("%s%s [%s] %s %dms", marker, sp.Name, sp.Status, sp.Kind, sp.DurationMs)
	if sp.RawSpanID != sp.SpanID {
		label += "  rawId=" + sp.RawSpanID
	}
	return fmt.Sprintf("  +%6dms |%s| %s", sp.loClock, bar, label)
}

func barMarker(sp *Span, uncertainRoot bool) string {
	if sp.Attempt > 0 {
		tag := fmt.Sprintf("[R%d", sp.Attempt)
		if sp.Status == "error" {
			tag += " ERROR!"
		}
		return tag + "] "
	}
	if uncertainRoot {
		return "[MISSING-PARENT?] "
	}
	if len(sp.RecordIDs) > 1 {
		return fmt.Sprintf("[DUP×%d] ", len(sp.RecordIDs))
	}
	if sp.Status == "error" && sp.DurationMs < 0 {
		return "[ERROR! CLOCK-SKEW!] "
	}
	if sp.Status == "error" {
		return "[ERROR!] "
	}
	return ""
}

func renderClockSkewWarning(sp *Span) string {
	start := MustParseTimestamp(sp.StartTime).UTC().Format("15:04:05.000")
	end := MustParseTimestamp(sp.EndTime).UTC().Format("15:04:05.000")
	return fmt.Sprintf("           ⚠ time inversion: startTime=%s endTime=%s (bar uses min/max bounds)", start, end)
}

func renderCILine(ci *ConcurrencyInterval) string {
	startMs := OffsetMs(MustParseTimestamp(ci.StartTime))
	endMs := OffsetMs(MustParseTimestamp(ci.EndTime))
	return fmt.Sprintf("   %s +%6dms~+%6dms %8.1fms  peak=%d  active=[%s]",
		ci.ID, startMs, endMs, float64(ci.DurationMs), ci.MaxConcurrency, strings.Join(ci.ActiveSpanIDs, ", "))
}

func renderTreeNodes(nodes []*TreeNode, indent string) []string {
	var lines []string
	for i, node := range nodes {
		last := i == len(nodes)-1
		connector := "├─"
		if last {
			connector = "└─"
		}
		lines = append(lines, indent+connector+" "+treeLabel(node))
		childIndent := indent + "│  "
		if last {
			childIndent = indent + "   "
		}
		if len(node.Children) > 0 {
			lines = append(lines, renderTreeNodes(node.Children, childIndent)...)
		}
	}
	return lines
}

func treeLabel(node *TreeNode) string {
	sp := node.Span
	label := fmt.Sprintf("%s [%s/%s]", sp.SpanID, sp.Kind, sp.Status)
	if sp.Status == "error" {
		label += " ERROR"
	}
	if node.Uncertain {
		label += fmt.Sprintf("  [?UNCERTAIN: declared parent %s/%s MISSING — kept as root, no inferred edge]",
			sp.ParentSpanID, sp.RawParentSpanID)
	}
	return label
}
