package tracechain

import (
	"fmt"
	"sort"
)

func (b *Builder) analyze() (*Summary, *AnomaliesDoc) {
	b.classifySpanKinds()

	traceIDs := b.sortedTraceIDs()
	spansByID := b.spans

	var traces []*TraceSummary
	var edges []*Edge
	var allCIs []*ConcurrencyInterval
	var overlaps []*OverlapObs
	var proximities []*ProximityObs
	ciCounter := 0
	traceSpanOrder := make(map[string][]*Span)

	for _, traceID := range traceIDs {
		traceSpans := b.spansForTrace(traceID) // raw start-time order
		traceSpanOrder[traceID] = traceSpans
		arrivalOrdered := b.spansArrivalOrder(traceID)
		rawTraceID := traceSpans[0].RawTraceID

		traceEdges := b.buildEdges(traceID, traceSpans)
		edges = append(edges, traceEdges...)

		cis, ciIDs := buildCIs(traceID, traceSpans, &ciCounter)
		allCIs = append(allCIs, cis...)
		overlaps = append(overlaps, buildOverlapObservations(traceID, arrivalOrdered, traceEdges, spansByID)...)
		window := b.ds.Meta.ProximityWindowMs
		proximities = append(proximities, buildProximityObservations(traceID, traceSpans, window, traceEdges, spansByID)...)

		traces = append(traces, &TraceSummary{
			TraceID:                traceID,
			RawTraceID:             rawTraceID,
			SpanCount:              len(traceSpans),
			Spans:                  traceSpans,
			ConcurrencyIntervalIDs: ciIDs,
		})
	}

	sort.SliceStable(edges, func(i, j int) bool {
		if edges[i].TraceID != edges[j].TraceID {
			return edges[i].TraceID < edges[j].TraceID
		}
		return edges[i].ID < edges[j].ID
	})

	missing := b.buildMissingSpans(edges)
	missingByChild := make(map[string]*MissingSpan)
	for _, m := range missing {
		missingByChild[m.TraceID+"\x00"+m.ReferencedBySpanID] = m
	}
	for _, tr := range traces {
		rootIDs, tree := b.buildTree(tr.TraceID, traceSpanOrder[tr.TraceID], missingByChild)
		tr.RootSpanIDs = rootIDs
		tr.Tree = tree
	}
	chains := b.buildRetryChains(traceIDs, edges)
	uncertainties := b.buildUncertainties(chains, missing)
	issues := b.buildIssues(missing)
	failureRecords := b.buildFailureRecords()
	fragments := b.sortedFragments()

	cross := buildCrossTraceObservations(b.spanInsert)

	counts := Counts{
		Records:                len(b.ds.Records),
		Fragments:              len(b.ds.Fragments),
		Spans:                  len(b.spans),
		Edges:                  len(edges),
		ResolvedEdges:          countEdges(edges, "resolved"),
		UnresolvedEdges:        countEdges(edges, "unresolved"),
		RetryChains:            len(chains),
		ConcurrencyIntervals:   len(allCIs),
		OverlapObservations:    len(overlaps),
		ProximityObservations:  len(proximities),
		CrossTraceObservations: len(cross),
		MissingSpans:           len(missing),
		Uncertainties:          len(uncertainties),
		Issues:                 len(issues),
		FailedSpans:            countFailedSpans(b.spanInsert),
		DuplicateMergedRecords: len(b.mergeEvents),
		IdentifierObservations: len(b.idObs),
		IdentifierChanges:      b.buildIdentifierDoc().ChangedCount,
	}

	summary := &Summary{
		Schema:                 SchemaSummary,
		Tool:                   ToolName,
		Dataset:                b.ds.Meta,
		Counts:                 counts,
		ProcessingStatusCounts: b.procCounts,
		Traces:                 traces,
		Edges:                  edges,
		RetryChains:            chains,
		ConcurrencyIntervals:   allCIs,
		OverlapObservations:    overlaps,
		ProximityObservations:  proximities,
		CrossTraceObservations: cross,
		MissingSpans:           missing,
		Uncertainties:          uncertainties,
		Issues:                 issues,
	}

	anomalies := &AnomaliesDoc{
		Schema:         SchemaAnomalies,
		Tool:           ToolName,
		DatasetID:      b.ds.Meta.DatasetID,
		DatasetVersion: b.ds.Meta.Version,
		IssueCount:     len(issues),
		Issues:         issues,
		Fragments:      fragments,
		FailureRecords: failureRecords,
		MissingSpans:   missing,
		Uncertainties:  uncertainties,
	}
	return summary, anomalies
}

func (b *Builder) classifySpanKinds() {
	for _, sp := range b.spanInsert {
		var kinds []string
		if sp.DurationMs < 0 {
			kinds = append(kinds, "time_inversion")
		}
		if sp.Status == "error" {
			kinds = append(kinds, "failed_span")
		}
		if sp.ProcessingStatus == "failed" {
			kinds = append(kinds, "processing_failed")
		}
		if len(sp.RecordIDs) > 1 {
			kinds = append(kinds, "duplicate_span_record")
		}
		if len(kinds) > 0 {
			sp.IssueKinds = kinds
		}
	}
}

func (b *Builder) sortedTraceIDs() []string {
	set := make(map[string]struct{})
	for _, sp := range b.spanInsert {
		set[sp.TraceID] = struct{}{}
	}
	ids := make([]string, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// spansForTrace returns spans sorted by raw start time (the order used by the
// timeline bars and the trace span array). The clock-skew span keeps its raw
// inverted start value and therefore sorts after job-a3.
func (b *Builder) spansForTrace(traceID string) []*Span {
	var out []*Span
	for _, sp := range b.spanInsert {
		if sp.TraceID == traceID {
			out = append(out, sp)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].startClock != out[j].startClock {
			return out[i].startClock < out[j].startClock
		}
		return out[i].ArrivalSeqs[0] < out[j].ArrivalSeqs[0]
	})
	return out
}

// spansArrivalOrder returns trace spans in first-arrival (creation) order,
// which determines the canonical pair orientation for observations.
func (b *Builder) spansArrivalOrder(traceID string) []*Span {
	var out []*Span
	for _, sp := range b.spanInsert {
		if sp.TraceID == traceID {
			out = append(out, sp)
		}
	}
	return out
}

func (b *Builder) buildEdges(traceID string, traceSpans []*Span) []*Edge {
	var edges []*Edge
	for _, sp := range traceSpans {
		recordID := sp.RecordIDs[0]
		if sp.ParentSpanID != "" {
			resolved := b.spanExists(traceID, sp.ParentSpanID)
			e := &Edge{
				ID:          "parent_child:" + sp.ParentSpanID + "->" + sp.SpanID,
				TraceID:     traceID,
				Kind:        "parent_child",
				From:        sp.ParentSpanID,
				FromRawID:   sp.RawParentSpanID,
				To:          sp.SpanID,
				ToRawID:     sp.RawSpanID,
				SourceField: "parentSpanId",
				RecordID:    recordID,
			}
			if resolved {
				e.Status = "resolved"
			} else {
				e.Status = "unresolved"
				e.Uncertain = true
				e.Note = "explicit parentSpanId points to a span that is missing from the dataset; relation is declared but unverified"
			}
			edges = append(edges, e)
		}
		if sp.RetryOf != "" {
			resolved := b.spanExists(traceID, sp.RetryOf)
			e := &Edge{
				ID:          "retry:" + sp.RetryOf + "->" + sp.SpanID,
				TraceID:     traceID,
				Kind:        "retry",
				From:        sp.RetryOf,
				FromRawID:   sp.RawRetryOf,
				To:          sp.SpanID,
				ToRawID:     sp.RawSpanID,
				SourceField: "retryOf",
				RecordID:    recordID,
			}
			if resolved {
				e.Status = "resolved"
			} else {
				e.Status = "unresolved"
				e.Uncertain = true
				e.Note = "explicit retryOf points to a span that is missing from the dataset; relation is declared but unverified"
			}
			edges = append(edges, e)
		}
	}
	return edges
}

// buildTree attaches resolved parent-child edges. Spans without a resolved
// parent become roots (including spans whose explicit parent target is
// missing); such roots carry Uncertain=true.
func (b *Builder) buildTree(traceID string, ordered []*Span, missingByChild map[string]*MissingSpan) ([]string, []*TreeNode) {
	byID := make(map[string]*Span, len(ordered))
	for _, sp := range ordered {
		byID[sp.SpanID] = sp
	}
	children := make(map[string][]*Span)
	var roots []*Span
	for _, sp := range ordered {
		if sp.ParentSpanID != "" && b.spanExists(traceID, sp.ParentSpanID) {
			children[sp.ParentSpanID] = append(children[sp.ParentSpanID], sp)
		} else {
			roots = append(roots, sp)
		}
	}
	rootIDs := make([]string, 0, len(roots))
	var nodes []*TreeNode
	var build func(sp *Span, uncertain bool, missingRef *MissingSpan) *TreeNode
	build = func(sp *Span, uncertain bool, missingRef *MissingSpan) *TreeNode {
		kids := children[sp.SpanID]
		var childNodes []*TreeNode
		for _, kid := range kids {
			childNodes = append(childNodes, build(kid, false, nil))
		}
		return &TreeNode{Span: sp, MissingRef: missingRef, Uncertain: uncertain, Children: childNodes}
	}
	for _, root := range roots {
		rootIDs = append(rootIDs, root.SpanID)
		uncertain := root.ParentSpanID != "" && !b.spanExists(traceID, root.ParentSpanID)
		var ref *MissingSpan
		if uncertain {
			ref = missingByChild[traceID+"\x00"+root.SpanID]
		}
		nodes = append(nodes, build(root, uncertain, ref))
	}
	return rootIDs, nodes
}

func (b *Builder) buildMissingSpans(edges []*Edge) []*MissingSpan {
	var out []*MissingSpan
	for _, e := range edges {
		if e.Status != "unresolved" {
			continue
		}
		field, issue := "parentSpanId", "dangling_parent_reference"
		if e.Kind == "retry" {
			field, issue = "retryOf", "dangling_retry_target"
		}
		out = append(out, &MissingSpan{
			TraceID:            e.TraceID,
			Field:              field,
			Issue:              issue,
			ReferencedRawID:    e.FromRawID,
			ReferencedSpanID:   e.From,
			ReferencedBySpanID: e.To,
			ReferencedByRawID:  e.ToRawID,
			RecordID:           e.RecordID,
			Uncertain:          true,
			Detail:             fmt.Sprintf("no span record with canonical id %s in trace %s", e.From, e.TraceID),
		})
	}
	return out
}

func (b *Builder) buildRetryChains(traceIDs []string, edges []*Edge) []*RetryChain {
	chainSpans := make(map[string][]*Span)
	var chainIDs []string
	for _, sp := range b.spanInsert {
		if sp.RetryChainID == "" {
			continue
		}
		if _, ok := chainSpans[sp.RetryChainID]; !ok {
			chainIDs = append(chainIDs, sp.RetryChainID)
		}
		chainSpans[sp.RetryChainID] = append(chainSpans[sp.RetryChainID], sp)
	}
	sort.Strings(chainIDs)

	var chains []*RetryChain
	for _, chainID := range chainIDs {
		membersSpans := chainSpans[chainID]
		sort.SliceStable(membersSpans, func(i, j int) bool { return membersSpans[i].Attempt < membersSpans[j].Attempt })
		chain := &RetryChain{RetryChainID: chainID}
		var edgeIDs []string
		var missing []MissingAttempt
		broken := false
		for _, sp := range membersSpans {
			if chain.RawRetryChainID == "" {
				chain.RawRetryChainID = sp.RawRetryChainID
			}
			if chain.TraceID == "" {
				chain.TraceID = sp.TraceID
			}
			member := ChainMember{
				SpanID:    sp.SpanID,
				RawSpanID: sp.RawSpanID,
				Attempt:   sp.Attempt,
				StartTime: sp.StartTime,
				EndTime:   sp.EndTime,
				Status:    sp.Status,
				RecordIDs: append([]string(nil), sp.RecordIDs...),
				Failures:  sp.Failures,
			}
			chain.Members = append(chain.Members, member)
		}
		for _, e := range edges {
			if e.Kind != "retry" {
				continue
			}
			to := b.spanByID(e.TraceID, e.To)
			if to != nil && to.RetryChainID == chainID {
				edgeIDs = append(edgeIDs, e.ID)
				if e.Status == "unresolved" {
					broken = true
					missing = append(missing, MissingAttempt{
						ReferencedRawID:    e.FromRawID,
						ReferencedSpanID:   e.From,
						ReferencedBySpanID: e.To,
					})
				}
			}
		}
		sort.Strings(edgeIDs)
		chain.ExplicitRetryEdgeIDs = edgeIDs
		if len(missing) > 0 {
			chain.MissingAttempts = missing
		}
		chain.Broken = broken
		chains = append(chains, chain)
	}
	return chains
}

func (b *Builder) spanByID(traceID, spanID string) *Span {
	return b.spans[spanKey(traceID, spanID)]
}

func (b *Builder) buildUncertainties(chains []*RetryChain, missing []*MissingSpan) []*Uncertainty {
	var out []*Uncertainty
	next := 1
	add := func(u *Uncertainty) {
		u.ID = fmt.Sprintf("UNC-%03d", next)
		next++
		out = append(out, u)
	}
	for _, chain := range chains {
		for _, ma := range chain.MissingAttempts {
			add(&Uncertainty{
				Kind:       "dangling_retry_target",
				TraceID:    chain.TraceID,
				Subject:    ma.ReferencedSpanID,
				Reason:     "explicit retryOf link cannot be verified: target span absent",
				Detail:     fmt.Sprintf("no span record with canonical id %s in trace %s", ma.ReferencedSpanID, chain.TraceID),
				RelatedIDs: []string{ma.ReferencedBySpanID, ma.ReferencedSpanID},
			})
		}
	}
	for _, m := range missing {
		if m.Field != "parentSpanId" {
			continue
		}
		add(&Uncertainty{
			Kind:       "dangling_parent_reference",
			TraceID:    m.TraceID,
			Subject:    m.ReferencedSpanID,
			Reason:     "explicit parentSpanId link cannot be verified: target span absent",
			Detail:     m.Detail,
			RelatedIDs: []string{m.ReferencedBySpanID, m.ReferencedSpanID},
		})
	}
	for _, f := range b.sortedFragments() {
		add(&Uncertainty{
			Kind:       "malformed_fragment",
			TraceID:    CanonicalID(f.TraceID),
			Subject:    f.FragmentID,
			Reason:     "anomalous fragment could not be decoded into a span",
			Detail:     "anomalous fragment retained verbatim: " + f.Reason,
			RelatedIDs: []string{f.FragmentID},
		})
	}
	return out
}

func (b *Builder) buildIssues(missing []*MissingSpan) []*Issue {
	var issues []*Issue
	for _, m := range missing {
		if m.Field == "parentSpanId" {
			issues = append(issues, &Issue{
				Kind:     "dangling_parent_reference",
				TraceID:  m.TraceID,
				SpanID:   m.ReferencedBySpanID,
				RecordID: m.RecordID,
				Message:  fmt.Sprintf("parentSpanId references missing span %s (%s)", m.ReferencedRawID, m.ReferencedSpanID),
				At:       zeroTimestamp,
			})
		}
	}
	for _, m := range missing {
		if m.Field == "retryOf" {
			issues = append(issues, &Issue{
				Kind:     "dangling_retry_target",
				TraceID:  m.TraceID,
				SpanID:   m.ReferencedBySpanID,
				RecordID: m.RecordID,
				Message:  fmt.Sprintf("retryOf references missing span %s (%s)", m.ReferencedRawID, m.ReferencedSpanID),
				At:       zeroTimestamp,
			})
		}
	}
	for _, ev := range b.mergeEvents {
		issues = append(issues, &Issue{
			Kind:     "duplicate_span_record",
			TraceID:  ev.span.TraceID,
			SpanID:   ev.span.SpanID,
			RecordID: ev.incomingRecordID,
			Message:  "duplicate delivery merged into existing span; original record id preserved",
			At:       zeroTimestamp,
		})
	}
	for _, sp := range b.spanInsert {
		if sp.Status != "error" || len(sp.Failures) == 0 {
			continue
		}
		failure := sp.Failures[0]
		issues = append(issues, &Issue{
			Kind:     "failed_span",
			TraceID:  sp.TraceID,
			SpanID:   sp.SpanID,
			RecordID: sp.RecordIDs[0],
			Message:  fmt.Sprintf("span recorded with error status and %d failure record(s)", len(sp.Failures)),
			At:       failure.At,
		})
	}
	for _, f := range b.sortedFragments() {
		issues = append(issues, &Issue{
			Kind:        "malformed_fragment",
			TraceID:     CanonicalID(f.TraceID),
			RecordID:    f.FragmentID,
			Message:     "anomalous fragment retained verbatim: " + f.Reason,
			At:          zeroTimestamp,
			RawFragment: f.RawJSON,
		})
	}
	for _, r := range b.rejected {
		issues = append(issues, &Issue{
			Kind:     "missing_span_id",
			TraceID:  CanonicalID(r.TraceID),
			RecordID: r.RecordID,
			Message:  "record has no spanId; it is retained as an issue and never indexed",
			At:       zeroTimestamp,
		})
	}
	for _, sp := range b.spanInsert {
		if sp.ProcessingStatus != "failed" || sp.processError == "" {
			continue
		}
		issues = append(issues, &Issue{
			Kind:     "processing_failed",
			TraceID:  sp.TraceID,
			SpanID:   sp.SpanID,
			RecordID: sp.RecordIDs[0],
			Message:  sp.processError,
			At:       zeroTimestamp,
		})
	}
	for _, sp := range b.spanInsert {
		if sp.DurationMs >= 0 {
			continue
		}
		at := zeroTimestamp
		if len(sp.Failures) > 0 {
			at = sp.Failures[0].At
		}
		issues = append(issues, &Issue{
			Kind:     "time_inversion",
			TraceID:  sp.TraceID,
			SpanID:   sp.SpanID,
			RecordID: sp.RecordIDs[0],
			Message:  "endTime is before startTime; interval analysis uses min/max and the anomaly is retained",
			At:       at,
		})
	}
	return issues
}

func (b *Builder) buildFailureRecords() []*FailureRecord {
	var out []*FailureRecord
	for _, sp := range b.spanInsert {
		if sp.Status != "error" || len(sp.Failures) == 0 {
			continue
		}
		out = append(out, &FailureRecord{
			TraceID:   sp.TraceID,
			SpanID:    sp.SpanID,
			RawSpanID: sp.RawSpanID,
			SpanName:  sp.Name,
			Failure:   sp.Failures[0],
		})
	}
	return out
}

func (b *Builder) sortedFragments() []*RawFragment {
	frags := make([]*RawFragment, 0, len(b.ds.Fragments))
	for i := range b.ds.Fragments {
		frags = append(frags, &b.ds.Fragments[i])
	}
	sort.SliceStable(frags, func(i, j int) bool { return frags[i].ArrivalSeq < frags[j].ArrivalSeq })
	return frags
}

func countEdges(edges []*Edge, status string) int {
	n := 0
	for _, e := range edges {
		if e.Status == status {
			n++
		}
	}
	return n
}

func countFailedSpans(spans []*Span) int {
	n := 0
	for _, sp := range spans {
		if sp.Status == "error" {
			n++
		}
	}
	return n
}
