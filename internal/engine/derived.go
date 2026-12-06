package engine

import (
	"fmt"
	"sort"
	"strings"

	"ocrfix/internal/domain"
)

// TableInput defines one table row at registration time.
type TableInput struct {
	Col  string    `json:"col"`
	Span SpanInput `json:"span"`
}

// SpanInput references a rune range inside a fragment.
type SpanInput struct {
	FragmentID string `json:"fragment_id"`
	Start      int    `json:"start"`
	End        int    `json:"end"`
}

// RegisterDerivedInput creates downstream content from fragment spans.
type RegisterDerivedInput struct {
	Kind    string         `json:"kind"`
	Title   string         `json:"title"`
	Spans   []SpanInput    `json:"spans"`
	Columns []string       `json:"columns"`
	Rows    [][]TableInput `json:"rows"`
}

// Diagnostic explains how stale downstream content relates to changed text.
type Diagnostic struct {
	Stale              bool             `json:"stale"`
	ChangedDeps        []domain.Span    `json:"changed_deps"`
	BasisVersion       map[string]int64 `json:"basis_version"`
	CurrentVersion     map[string]int64 `json:"current_version"`
	StaleFragmentDiffs map[string]int64 `json:"stale_fragment_version_diffs"`
}

// DerivedView is one derived item plus its diagnostic payload.
type DerivedView struct {
	*domain.Derived
	Diagnostic Diagnostic `json:"diagnostic"`
}

// RegisterDerived validates spans, renders initial content and snapshots the
// basis fragment versions.
func (e *Engine) RegisterDerived(docID string, in RegisterDerivedInput) (*DerivedView, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.ensureArchives(); err != nil {
		return nil, err
	}
	if err := e.loadDoc(docID); err != nil {
		return nil, err
	}
	switch in.Kind {
	case domain.KindSummary, domain.KindTable, domain.KindCitation:
	default:
		return nil, fmt.Errorf("%w: kind must be summary, table or citation", ErrValidation)
	}
	spans, err := e.validateSpans(docID, in.Spans)
	if err != nil {
		return nil, err
	}
	if len(spans) == 0 && len(in.Rows) == 0 {
		return nil, fmt.Errorf("%w: at least one dependency span is required", ErrValidation)
	}

	now := e.timestamp()
	item := &domain.Derived{
		ID:           "der-" + newID(),
		DocID:        docID,
		Kind:         in.Kind,
		Title:        in.Title,
		Depends:      spans,
		BasisVersion: e.snapshotVersions(docID, spans),
		ChangedDeps:  []domain.Span{},
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if in.Kind == domain.KindTable {
		if err := e.buildTable(docID, item, in); err != nil {
			return nil, err
		}
	} else {
		item.Content = e.render(docID, item)
	}
	e.derived[docID] = append(e.derived[docID], item)
	if err := e.persistDoc(docID); err != nil {
		return nil, err
	}
	return e.viewOf(docID, item), nil
}

func (e *Engine) validateSpans(docID string, in []SpanInput) ([]domain.Span, error) {
	out := make([]domain.Span, 0, len(in))
	for _, spanIn := range in {
		frag, ok := e.docs[docID].Fragments[spanIn.FragmentID]
		if !ok {
			return nil, fmt.Errorf("%w: fragment %q", ErrNotFound, spanIn.FragmentID)
		}
		length := len(runesOf(frag.Text))
		if spanIn.Start < 0 || spanIn.End > length || spanIn.Start >= spanIn.End {
			return nil, fmt.Errorf("%w: span %s[%d:%d] invalid for length %d",
				ErrRange, spanIn.FragmentID, spanIn.Start, spanIn.End, length)
		}
		span := domain.Span{FragmentID: spanIn.FragmentID, Start: spanIn.Start, End: spanIn.End}
		if !containsSpan(out, span) {
			out = append(out, span)
		}
	}
	return out, nil
}

func (e *Engine) snapshotVersions(docID string, spans []domain.Span) map[string]int64 {
	versions := map[string]int64{}
	for _, span := range spans {
		if _, ok := versions[span.FragmentID]; !ok {
			versions[span.FragmentID] = e.docs[docID].Fragments[span.FragmentID].Version
		}
	}
	return versions
}

func (e *Engine) spanText(docID string, span domain.Span) string {
	runes := runesOf(e.docs[docID].Fragments[span.FragmentID].Text)
	return string(runes[span.Start:span.End])
}

// render produces summary/citation content from dependency spans.
func (e *Engine) render(docID string, item *domain.Derived) domain.Rendered {
	parts := make([]string, 0, len(item.Depends))
	for _, span := range item.Depends {
		parts = append(parts, e.spanText(docID, span))
	}
	joined := strings.Join(parts, " ")
	if item.Kind == domain.KindCitation {
		return domain.Rendered{Text: "《" + joined + "》"}
	}
	return domain.Rendered{Text: joined}
}

// buildTable renders a table from explicit row/cell span definitions.
func (e *Engine) buildTable(docID string, item *domain.Derived, in RegisterDerivedInput) error {
	if len(in.Rows) == 0 {
		return fmt.Errorf("%w: table requires at least one row", ErrValidation)
	}
	var rows []domain.TableRow
	cellSpans := [][]domain.Span{}
	for rowIndex, row := range in.Rows {
		var cells []domain.TableCell
		var rowSpans []domain.Span
		for cellIndex, cellIn := range row {
			span, err := e.validateSpans(docID, []SpanInput{cellIn.Span})
			if err != nil {
				return fmt.Errorf("row %d cell %d: %w", rowIndex, cellIndex, err)
			}
			if !containsSpan(item.Depends, span[0]) {
				item.Depends = append(item.Depends, span[0])
			}
			col := cellIn.Col
			if col == "" && cellIndex < len(in.Columns) {
				col = in.Columns[cellIndex]
			}
			cells = append(cells, domain.TableCell{Col: col, Value: e.spanText(docID, span[0])})
			rowSpans = append(rowSpans, span[0])
		}
		rows = append(rows, domain.TableRow{Cells: cells})
		cellSpans = append(cellSpans, rowSpans)
	}
	item.CellSpans = cellSpans
	item.BasisVersion = e.snapshotVersions(docID, item.Depends)
	item.Content = domain.Rendered{TableRows: rows}
	return nil
}

// ListDerived returns all downstream items of a document with diagnostics.
func (e *Engine) ListDerived(docID string) ([]DerivedView, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.loadDoc(docID); err != nil {
		return nil, err
	}
	items := e.derived[docID]
	out := make([]DerivedView, 0, len(items))
	for _, item := range items {
		out = append(out, *e.viewOf(docID, item))
	}
	return out, nil
}

// GetDerived returns one downstream item with diagnostics.
func (e *Engine) GetDerived(docID, derivedID string) (*DerivedView, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.loadDoc(docID); err != nil {
		return nil, err
	}
	for _, item := range e.derived[docID] {
		if item.ID == derivedID {
			return e.viewOf(docID, item), nil
		}
	}
	return nil, fmt.Errorf("%w: derived %q", ErrNotFound, derivedID)
}

func (e *Engine) viewOf(docID string, item *domain.Derived) *DerivedView {
	current := map[string]int64{}
	diffs := map[string]int64{}
	ids := make([]string, 0, len(item.BasisVersion))
	for fragmentID := range item.BasisVersion {
		ids = append(ids, fragmentID)
	}
	sort.Strings(ids)
	for _, fragmentID := range ids {
		cur := e.docs[docID].Fragments[fragmentID].Version
		current[fragmentID] = cur
		if delta := cur - item.BasisVersion[fragmentID]; delta > 0 {
			diffs[fragmentID] = delta
		}
	}
	changed := item.ChangedDeps
	if changed == nil {
		changed = []domain.Span{}
	}
	return &DerivedView{
		Derived: item,
		Diagnostic: Diagnostic{
			Stale:              item.Stale,
			ChangedDeps:        changed,
			BasisVersion:       cloneVersions(item.BasisVersion),
			CurrentVersion:     current,
			StaleFragmentDiffs: diffs,
		},
	}
}

func cloneVersions(in map[string]int64) map[string]int64 {
	out := make(map[string]int64, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
