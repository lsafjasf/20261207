package tracechain

import (
	"sort"
	"time"
)

const (
	noteOverlapAncestor = "overlap is expected nesting of an explicit parent-child trace link; overlap itself is not the call evidence"
	noteOverlapSiblings = "sibling spans share an explicit parent but have no link to each other; overlapping execution is concurrent fan-out, not an A->B call"
	noteOverlapUnlinked = "spans overlap in time without any explicit identifier link; concurrency is observed but no causal call is asserted"
	noteProxSibling     = "time-adjacent sibling spans: no explicit edge; call order must not be inferred from proximity"
	noteProxUnlinked    = "time-adjacent spans without any explicit link; relationship is uncertain and not inferred"
	noteProxRetry       = "sequential retry attempts are connected by explicit retryOf; the time gap is only scheduling"
	noteCrossTrace      = "spans belong to different traces and overlap in wall time; trace context boundary prevents any call inference"
)

func formatClock(ms int64) string {
	return FormatTimestamp(baseClock.Add(time.Duration(ms) * time.Millisecond))
}

func min64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// buildCIs runs the endpoint sweep for one trace. Segments with at least two
// active spans become concurrency intervals. The id counter is shared across
// traces so ids are global CI-001..CI-022 in trace/time order.
func buildCIs(traceID string, ordered []*Span, nextID *int) ([]*ConcurrencyInterval, []string) {
	pointSet := make(map[int64]struct{})
	for _, sp := range ordered {
		pointSet[sp.loClock] = struct{}{}
		pointSet[sp.hiClock] = struct{}{}
	}
	points := make([]int64, 0, len(pointSet))
	for t := range pointSet {
		points = append(points, t)
	}
	sort.Slice(points, func(i, j int) bool { return points[i] < points[j] })

	var cis []*ConcurrencyInterval
	var ids []string
	for i := 0; i+1 < len(points); i++ {
		start, end := points[i], points[i+1]
		var active []*Span
		for _, sp := range ordered {
			if sp.loClock <= start && sp.hiClock >= end {
				active = append(active, sp)
			}
		}
		if len(active) < 2 {
			continue
		}
		*nextID++
		id := fmtCIID(*nextID)
		activeIDs := make([]string, 0, len(active))
		members := make([]CIMember, 0, len(active))
		for _, sp := range active {
			activeIDs = append(activeIDs, sp.SpanID)
		}
		sort.Strings(activeIDs)
		// members keep the trace's raw start-time order (ordered).
		for _, sp := range ordered {
			if containsSpan(active, sp) {
				members = append(members, CIMember{
					SpanID:    sp.SpanID,
					RawSpanID: sp.RawSpanID,
					Name:      sp.Name,
					StartTime: sp.StartTime,
					EndTime:   sp.EndTime,
					Status:    sp.Status,
				})
			}
		}
		cis = append(cis, &ConcurrencyInterval{
			ID:             id,
			TraceID:        traceID,
			StartTime:      formatClock(start),
			EndTime:        formatClock(end),
			DurationMs:     end - start,
			MaxConcurrency: len(active),
			ActiveSpanIDs:  activeIDs,
			Members:        members,
		})
		ids = append(ids, id)
	}
	return cis, ids
}

func fmtCIID(n int) string {
	return "CI-" + pad3(n)
}

func pad3(n int) string {
	if n < 10 {
		return "00" + itoaInt(n)
	}
	if n < 100 {
		return "0" + itoaInt(n)
	}
	return itoaInt(n)
}

func itoaInt(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func containsSpan(list []*Span, target *Span) bool {
	for _, sp := range list {
		if sp == target {
			return true
		}
	}
	return false
}

// pairRelation returns the explicit edge kind linking two spans, or "".
func pairRelation(edges []*Edge, traceID, x, y string) string {
	for _, e := range edges {
		if e.TraceID != traceID {
			continue
		}
		if (e.From == x && e.To == y) || (e.From == y && e.To == x) {
			return e.Kind
		}
	}
	return ""
}

func sameResolvedParent(spansByID map[string]*Span, traceID, x, y string) bool {
	px := resolvedParent(spansByID, traceID, x)
	py := resolvedParent(spansByID, traceID, y)
	return px != "" && px == py
}

func resolvedParent(spansByID map[string]*Span, traceID, spanID string) string {
	sp, ok := spansByID[spanKey(traceID, spanID)]
	if !ok || sp.ParentSpanID == "" {
		return ""
	}
	if _, exists := spansByID[spanKey(traceID, sp.ParentSpanID)]; !exists {
		return ""
	}
	return sp.ParentSpanID
}

type overlapCandidate struct {
	startMs int64
	obs     *OverlapObs
}

// buildOverlapObservations enumerates positive same-trace overlaps in
// first-arrival order (so spanA is always the earlier-arriving record) and
// returns them sorted by overlap start.
func buildOverlapObservations(traceID string, arrivalOrdered []*Span, edges []*Edge, spansByID map[string]*Span) []*OverlapObs {
	var candidates []overlapCandidate
	for i := 0; i < len(arrivalOrdered); i++ {
		for j := i + 1; j < len(arrivalOrdered); j++ {
			a, b := arrivalOrdered[i], arrivalOrdered[j]
			start := max64(a.loClock, b.loClock)
			end := min64(a.hiClock, b.hiClock)
			if end-start <= 0 {
				continue
			}
			rel := pairRelation(edges, traceID, a.SpanID, b.SpanID)
			role, causality, note := classifyOverlap(rel, sameResolvedParent(spansByID, traceID, a.SpanID, b.SpanID))
			candidates = append(candidates, overlapCandidate{
				startMs: start,
				obs: &OverlapObs{
					TraceID:          traceID,
					SpanA:            a.SpanID,
					SpanB:            b.SpanID,
					RawSpanA:         a.RawSpanID,
					RawSpanB:         b.RawSpanID,
					OverlapStart:     formatClock(start),
					OverlapEnd:       formatClock(end),
					OverlapMs:        end - start,
					ExplicitRelation: relOrNone(rel),
					PairRole:         role,
					Causality:        causality,
					Note:             note,
				},
			})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].startMs != candidates[j].startMs {
			return candidates[i].startMs < candidates[j].startMs
		}
		return candidates[i].obs.SpanA < candidates[j].obs.SpanA
	})
	out := make([]*OverlapObs, 0, len(candidates))
	for _, c := range candidates {
		out = append(out, c.obs)
	}
	return out
}

func classifyOverlap(rel string, siblings bool) (role, causality, note string) {
	switch rel {
	case "parent_child":
		return "ancestor_descendant", "explicit_structural_link", noteOverlapAncestor
	case "retry":
		return "retry_attempts", "explicit_retry_link", noteProxRetry
	}
	if siblings {
		return "siblings", "overlap_only_not_causal", noteOverlapSiblings
	}
	return "unlinked", "overlap_only_not_causal", noteOverlapUnlinked
}

func relOrNone(rel string) string {
	if rel == "" {
		return "none"
	}
	return rel
}

// buildProximityObservations finds non-overlapping same-trace pairs whose
// gap is within the configured window. Orientation follows wall time
// (earlier interval first); inferred is always false.
func buildProximityObservations(traceID string, startOrdered []*Span, windowMs int, edges []*Edge, spansByID map[string]*Span) []*ProximityObs {
	type proxCandidate struct {
		laterStart int64
		earlierID  string
		obs        *ProximityObs
	}
	var candidates []proxCandidate
	for i := 0; i < len(startOrdered); i++ {
		for j := i + 1; j < len(startOrdered); j++ {
			a, b := startOrdered[i], startOrdered[j]
			var earlier, later *Span
			var gap int64
			switch {
			case a.hiClock <= b.loClock:
				earlier, later, gap = a, b, b.loClock-a.hiClock
			case b.hiClock <= a.loClock:
				earlier, later, gap = b, a, a.loClock-b.hiClock
			default:
				continue // positive overlap handled elsewhere
			}
			if gap < 0 || int(gap) > windowMs {
				continue
			}
			rel := pairRelation(edges, traceID, earlier.SpanID, later.SpanID)
			note := noteProxUnlinked
			causality := "not_asserted"
			if rel == "retry" {
				note = noteProxRetry
				causality = "explicit_retry_link"
			} else if sameResolvedParent(spansByID, traceID, earlier.SpanID, later.SpanID) {
				note = noteProxSibling
			}
			candidates = append(candidates, proxCandidate{
				laterStart: later.startClock,
				earlierID:  earlier.SpanID,
				obs: &ProximityObs{
					TraceID:          traceID,
					EarlierSpanID:    earlier.SpanID,
					LaterSpanID:      later.SpanID,
					RawEarlierSpanID: earlier.RawSpanID,
					RawLaterSpanID:   later.RawSpanID,
					EarlierEndTime:   earlier.EndTime,
					LaterStartTime:   later.StartTime,
					GapMs:            gap,
					ExplicitRelation: relOrNone(rel),
					Causality:        causality,
					Inferred:         false,
					Note:             note,
				},
			})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].laterStart != candidates[j].laterStart {
			return candidates[i].laterStart < candidates[j].laterStart
		}
		return candidates[i].earlierID < candidates[j].earlierID
	})
	out := make([]*ProximityObs, 0, len(candidates))
	for _, c := range candidates {
		out = append(out, c.obs)
	}
	return out
}

// buildCrossTraceObservations enumerates positive overlaps across different
// traces. Orientation follows first-arrival order; trace boundaries forbid
// any call inference.
func buildCrossTraceObservations(allArrivalOrdered []*Span) []*CrossTraceObs {
	type crossCandidate struct {
		startMs int64
		obs     *CrossTraceObs
	}
	var candidates []crossCandidate
	for i := 0; i < len(allArrivalOrdered); i++ {
		for j := i + 1; j < len(allArrivalOrdered); j++ {
			a, b := allArrivalOrdered[i], allArrivalOrdered[j]
			if a.TraceID == b.TraceID {
				continue
			}
			start := max64(a.loClock, b.loClock)
			end := min64(a.hiClock, b.hiClock)
			if end-start <= 0 {
				continue
			}
			candidates = append(candidates, crossCandidate{
				startMs: start,
				obs: &CrossTraceObs{
					TraceA:       a.TraceID,
					TraceB:       b.TraceID,
					SpanA:        a.SpanID,
					SpanB:        b.SpanID,
					OverlapStart: formatClock(start),
					OverlapEnd:   formatClock(end),
					OverlapMs:    end - start,
					Note:         noteCrossTrace,
				},
			})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].startMs < candidates[j].startMs
	})
	out := make([]*CrossTraceObs, 0, len(candidates))
	for _, c := range candidates {
		out = append(out, c.obs)
	}
	return out
}
