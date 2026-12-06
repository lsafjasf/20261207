package tracechain

import (
	"fmt"
	"sort"
)

// zeroTimestamp is the Go zero time rendered as RFC3339, used for issues
// that have no meaningful event instant (reference/validation problems).
const zeroTimestamp = "0001-01-01T00:00:00Z"

// Builder runs the deterministic reconstruction pipeline over one dataset.
type Builder struct {
	ds *Dataset

	steps       []*ReplayStep
	spans       map[string]*Span
	spanInsert  []*Span
	mergeEvents []mergeEvent
	rejected    []*RawRecord

	idObs      []*IdentifierObs
	procCounts map[string]int
}

type mergeEvent struct {
	span             *Span
	incomingRecordID string
	seq              int
}

func spanKey(traceID, spanID string) string { return traceID + "\x00" + spanID }

// Build runs ingestion, identity diffing and analysis and returns the full
// report including rendered text documents.
func Build(ds *Dataset) (*Report, error) {
	b := &Builder{ds: ds, spans: make(map[string]*Span), procCounts: make(map[string]int)}
	if err := b.ingest(); err != nil {
		return nil, err
	}
	b.buildIdentifiers()

	summary, anomalies := b.analyze()
	timeline := RenderTimeline(summary, anomalies, ds)
	replayText := RenderReplayOutput(b.steps, timeline)

	replayDoc := &ReplayDoc{
		Schema:     SchemaReplay,
		Tool:       ToolName,
		DatasetID:  ds.Meta.DatasetID,
		TotalSteps: len(b.steps),
		Steps:      b.steps,
	}
	idDoc := b.buildIdentifierDoc()

	return &Report{
		Dataset:       ds,
		Replay:        replayDoc,
		Identifiers:   idDoc,
		Anomalies:     anomalies,
		Summary:       summary,
		QueryTimeline: timeline,
		ReplayOutput:  replayText,
	}, nil
}

type seqItem struct {
	seq  int
	kind string
	rec  *RawRecord
	frag *RawFragment
}

func (b *Builder) ingest() error {
	items := make([]seqItem, 0, len(b.ds.Records)+len(b.ds.Fragments))
	for i := range b.ds.Records {
		r := &b.ds.Records[i]
		items = append(items, seqItem{seq: r.ArrivalSeq, kind: "record", rec: r})
	}
	for i := range b.ds.Fragments {
		f := &b.ds.Fragments[i]
		items = append(items, seqItem{seq: f.ArrivalSeq, kind: "fragment", frag: f})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].seq < items[j].seq })

	for _, item := range items {
		if item.kind == "fragment" {
			b.ingestFragment(item.frag)
			continue
		}
		if err := b.ingestRecord(item.rec); err != nil {
			return err
		}
	}
	return nil
}

func (b *Builder) ingestFragment(frag *RawFragment) {
	b.steps = append(b.steps, &ReplayStep{
		ArrivalSeq:     frag.ArrivalSeq,
		ItemID:         frag.FragmentID,
		ItemKind:       "fragment",
		Action:         "fragment",
		SpanCountAfter: len(b.spans),
		Note:           frag.Reason,
	})
}

func (b *Builder) ingestRecord(r *RawRecord) error {
	b.procCounts[r.ProcessingStatus]++
	canonTrace := CanonicalID(r.TraceID)

	if r.SpanID == "" {
		b.rejected = append(b.rejected, r)
		b.steps = append(b.steps, &ReplayStep{
			ArrivalSeq:       r.ArrivalSeq,
			ItemID:           r.RecordID,
			ItemKind:         "record",
			Action:           "rejected",
			SpanCountAfter:   len(b.spans),
			ProcessingStatus: r.ProcessingStatus,
			Note:             "missing spanId",
		})
		return nil
	}

	canonSpan := CanonicalID(r.SpanID)
	key := spanKey(canonTrace, canonSpan)
	if existing, ok := b.spans[key]; ok {
		existing.RecordIDs = append(existing.RecordIDs, r.RecordID)
		existing.ArrivalSeqs = append(existing.ArrivalSeqs, r.ArrivalSeq)
		existing.ProcessingStatuses = append(existing.ProcessingStatuses, r.ProcessingStatus)
		existing.ProcessingStatus = r.ProcessingStatus
		b.mergeEvents = append(b.mergeEvents, mergeEvent{span: existing, incomingRecordID: r.RecordID, seq: r.ArrivalSeq})
		b.steps = append(b.steps, &ReplayStep{
			ArrivalSeq:       r.ArrivalSeq,
			ItemID:           r.RecordID,
			ItemKind:         "record",
			SpanID:           canonSpan,
			Action:           "merged",
			SpanCountAfter:   len(b.spans),
			ProcessingStatus: r.ProcessingStatus,
			Note:             "duplicate span identity merged; original record id retained",
		})
		return nil
	}

	span, err := newSpan(r, canonTrace, canonSpan)
	if err != nil {
		return fmt.Errorf("record %s: %w", r.RecordID, err)
	}
	b.spans[key] = span
	b.spanInsert = append(b.spanInsert, span)
	b.steps = append(b.steps, &ReplayStep{
		ArrivalSeq:       r.ArrivalSeq,
		ItemID:           r.RecordID,
		ItemKind:         "record",
		SpanID:           canonSpan,
		Action:           "created",
		SpanCountAfter:   len(b.spans),
		ProcessingStatus: r.ProcessingStatus,
	})
	return nil
}

func newSpan(r *RawRecord, canonTrace, canonSpan string) (*Span, error) {
	start, err := ParseTimestamp(r.StartTime)
	if err != nil {
		return nil, fmt.Errorf("startTime is not RFC3339: %q", r.StartTime)
	}
	end, err := ParseTimestamp(r.EndTime)
	if err != nil {
		return nil, fmt.Errorf("endTime is not RFC3339: %q", r.EndTime)
	}
	startOffset := OffsetMs(start)
	endOffset := OffsetMs(end)
	lo, hi := startOffset, endOffset
	if hi < lo {
		lo, hi = hi, lo
	}
	return &Span{
		TraceID:            canonTrace,
		RawTraceID:         r.TraceID,
		SpanID:             canonSpan,
		RawSpanID:          r.SpanID,
		ParentSpanID:       CanonicalID(r.ParentSpanID),
		RawParentSpanID:    r.ParentSpanID,
		RetryChainID:       CanonicalID(r.RetryChainID),
		RawRetryChainID:    r.RetryChainID,
		RetryOf:            CanonicalID(r.RetryOf),
		RawRetryOf:         r.RetryOf,
		Attempt:            r.Attempt,
		Name:               r.Name,
		Kind:               r.Kind,
		StartTime:          r.StartTime,
		EndTime:            r.EndTime,
		DurationMs:         endOffset - startOffset,
		Status:             r.Status,
		Attributes:         r.Attributes,
		Failures:           r.Failures,
		RecordIDs:          []string{r.RecordID},
		ArrivalSeqs:        []int{r.ArrivalSeq},
		ProcessingStatuses: []string{r.ProcessingStatus},
		ProcessingStatus:   r.ProcessingStatus,
		startClock:         startOffset,
		endClock:           endOffset,
		loClock:            lo,
		hiClock:            hi,
		processError:       r.ProcessError,
	}, nil
}

func (b *Builder) spanExists(traceID, spanID string) bool {
	_, ok := b.spans[spanKey(traceID, spanID)]
	return ok
}

// sortedRecords returns records in arrival-seq order.
func (b *Builder) sortedRecords() []*RawRecord {
	records := make([]*RawRecord, 0, len(b.ds.Records))
	for i := range b.ds.Records {
		records = append(records, &b.ds.Records[i])
	}
	sort.SliceStable(records, func(i, j int) bool { return records[i].ArrivalSeq < records[j].ArrivalSeq })
	return records
}

func (b *Builder) buildIdentifiers() {
	for _, r := range b.sortedRecords() {
		canonTrace := CanonicalID(r.TraceID)
		add := func(field, raw, canon, resolution string) {
			b.idObs = append(b.idObs, &IdentifierObs{
				TraceID:        canonTrace,
				RecordID:       r.RecordID,
				SpanName:       r.Name,
				Field:          field,
				RawValue:       raw,
				CanonicalValue: canon,
				Changed:        raw != canon,
				Resolution:     resolution,
			})
		}
		add("traceId", r.TraceID, canonTrace, "trace_context")
		if r.SpanID != "" {
			add("spanId", r.SpanID, CanonicalID(r.SpanID), "own_identity")
		}
		if r.ParentSpanID != "" {
			target := CanonicalID(r.ParentSpanID)
			resolution := "reference_resolved"
			if !b.spanExists(canonTrace, target) {
				resolution = "reference_missing"
			}
			add("parentSpanId", r.ParentSpanID, target, resolution)
		}
		if r.RetryChainID != "" {
			add("retryChainId", r.RetryChainID, CanonicalID(r.RetryChainID), "grouping_key")
		}
		if r.RetryOf != "" {
			target := CanonicalID(r.RetryOf)
			resolution := "reference_resolved"
			if !b.spanExists(canonTrace, target) {
				resolution = "reference_missing"
			}
			add("retryOf", r.RetryOf, target, resolution)
		}
	}
}

func (b *Builder) buildIdentifierDoc() *IdentifierDoc {
	changes := make([]*IdentifierObs, 0)
	for _, obs := range b.idObs {
		if obs.Changed {
			changes = append(changes, obs)
		}
	}
	return &IdentifierDoc{
		Schema:                      SchemaIdentifiers,
		Tool:                        ToolName,
		DatasetID:                   b.ds.Meta.DatasetID,
		TotalIdentifierObservations: len(b.idObs),
		ChangedCount:                len(changes),
		Identifiers:                 b.idObs,
		Changes:                     changes,
	}
}
