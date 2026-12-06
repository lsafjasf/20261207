package tracechain

import (
	"fmt"
	"strings"
)

func renderGlobalSections(s *Summary, a *AnomaliesDoc) []string {
	var lines []string
	add := func(v string) { lines = append(lines, v) }

	add(ruleLine)
	add(" 重试链 RETRY CHAINS (grouped by explicit retryChainId; links require retryOf):")
	for _, chain := range s.RetryChains {
		statusWord := "intact"
		if chain.Broken {
			statusWord = "BROKEN-MISSING-ATTEMPT?"
		}
		add(fmt.Sprintf("  CHAIN %s (raw=%s) trace=%s -> %s, attempts=%d, explicitRetryEdges=%d",
			chain.RetryChainID, chain.RawRetryChainID, chain.TraceID, statusWord, len(chain.Members), len(chain.ExplicitRetryEdgeIDs)))
		for _, m := range chain.Members {
			row := fmt.Sprintf("    attempt %d: %s (raw=%s) %s~%s status=%s",
				m.Attempt, m.SpanID, m.RawSpanID, clock3(m.StartTime), clock3(m.EndTime), m.Status)
			if len(m.Failures) > 0 {
				f := m.Failures[0]
				row += fmt.Sprintf(" failure=%s(%s,retryable=%t)", f.Code, f.Type, f.Retryable)
			}
			row += " records=" + strings.Join(m.RecordIDs, ",")
			add(row)
		}
		for _, ma := range chain.MissingAttempts {
			add(fmt.Sprintf("    [UNCERTAIN] retryOf %s (raw=%s) referenced by %s but no attempt span exists",
				ma.ReferencedSpanID, ma.ReferencedRawID, ma.ReferencedBySpanID))
		}
	}
	add("")

	add(ruleLine)
	add(" 显式关系边 EXPLICIT EDGES (the only causal/call assertions in this report):")
	for _, e := range s.Edges {
		add(renderEdgeLine(e))
	}
	add("")

	add(ruleLine)
	add(" 时间观测 TIME OBSERVATIONS (overlap/proximity; never converted into call edges):")
	for _, o := range s.OverlapObservations {
		add(fmt.Sprintf("  [OVERLAP %7.1fms] %s: %s ∥ %s | explicit=%s role=%s causality=%s",
			float64(o.OverlapMs), o.TraceID, o.SpanA, o.SpanB, o.ExplicitRelation, o.PairRole, o.Causality))
		add("      note: " + o.Note)
	}
	for _, o := range s.ProximityObservations {
		add(fmt.Sprintf("  [PROXIMITY gap=%6.1fms] %s: %s -> %s | explicit=%s causality=%s inferred=%t",
			float64(o.GapMs), o.TraceID, o.EarlierSpanID, o.LaterSpanID, o.ExplicitRelation, o.Causality, o.Inferred))
		add("      note: " + o.Note)
	}
	for _, o := range s.CrossTraceObservations {
		add(fmt.Sprintf("  [CROSS-TRACE OVERLAP %7.1fms] %s/%s ∥ %s/%s",
			float64(o.OverlapMs), o.TraceA, o.SpanA, o.TraceB, o.SpanB))
	}
	add("      note: cross-trace wall-time overlap only; trace context boundary prevents any call inference (full list in trace-summary.json)")
	add("")

	add(ruleLine)
	add(" 不确定标注 UNCERTAINTIES (missing spans / unreadable fragments; no guessing):")
	for _, u := range s.Uncertainties {
		add(fmt.Sprintf("  %s [%s] trace=%s subject=%s", u.ID, u.Kind, u.TraceID, u.Subject))
		add("      reason: " + u.Reason)
		add("      detail: " + u.Detail)
		add("      related: " + strings.Join(u.RelatedIDs, ", "))
	}
	add("")

	add(ruleLine)
	add(" 异常片段与失败记录 ANOMALIES & FAILURES (full raw evidence archived to artifacts/anomalies.json):")
	for _, fr := range a.FailureRecords {
		f := fr.Failure
		add(fmt.Sprintf("  [FAILURE] %s/%s (%s) at %s code=%s type=%s retryable=%t: %s",
			fr.TraceID, fr.SpanID, fr.SpanName, clock3(f.At), f.Code, f.Type, f.Retryable, f.Message))
	}
	add(fmt.Sprintf("  failure records total=%d; issues total=%d; raw fragments retained=%d",
		len(a.FailureRecords), a.IssueCount, len(a.Fragments)))

	add(ruleLine)
	add(" 结论 Contract: 上述因果/调用关系全部来自显式标识链接；并发区间与邻近观测不产生边。")
	add(" 缺失 Span 与坏片段均以 uncertain/issue 保留原始标识与差异，并归档至 artifacts JSON。")
	add(bannerLine)
	return lines
}

func renderEdgeLine(e *Edge) string {
	tag := e.Status
	if e.Uncertain {
		tag += " UNCERTAIN"
	}
	line := fmt.Sprintf("  [%s/%s] %s -> %s via %s (record=%s)",
		e.Kind, tag, e.From, e.To, e.SourceField, e.RecordID)
	var raw strings.Builder
	if e.FromRawID != e.From {
		raw.WriteString("  rawFrom=" + e.FromRawID)
	}
	if e.ToRawID != e.To {
		raw.WriteString(" rawTo=" + e.ToRawID)
	}
	line += raw.String()
	if e.Note != "" {
		line += "  // " + e.Note
	}
	return line
}

func clock3(ts string) string {
	t, err := ParseTimestamp(ts)
	if err != nil {
		return ts
	}
	return t.UTC().Format("15:04:05.000")
}
