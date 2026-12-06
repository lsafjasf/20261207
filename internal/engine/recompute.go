package engine

import (
	"fmt"

	"ocrfix/internal/domain"
)

// RecomputeResult reports what was recomputed and what was skipped because it
// was still consistent with the current fragment versions.
type RecomputeResult struct {
	RecomputedIDs []string      `json:"recomputed_ids"`
	SkippedIDs    []string      `json:"skipped_ids"`
	Recomputed    int           `json:"recomputed"`
	Skipped       int           `json:"skipped"`
	Views         []DerivedView `json:"views"`
}

// RecomputeAll recomputes every stale derived item of the document; fresh
// items are skipped, which keeps unrelated paragraphs untouched.
func (e *Engine) RecomputeAll(docID string) (*RecomputeResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.ensureArchives(); err != nil {
		return nil, err
	}
	if err := e.loadDoc(docID); err != nil {
		return nil, err
	}
	result := &RecomputeResult{Views: []DerivedView{}}
	for _, item := range e.derived[docID] {
		if item.Stale || e.hasVersionDelta(docID, item) {
			e.recomputeOne(docID, item)
			result.RecomputedIDs = append(result.RecomputedIDs, item.ID)
		} else {
			result.SkippedIDs = append(result.SkippedIDs, item.ID)
		}
		result.Views = append(result.Views, *e.viewOf(docID, item))
	}
	result.Recomputed = len(result.RecomputedIDs)
	result.Skipped = len(result.SkippedIDs)
	if err := e.persistDoc(docID); err != nil {
		return nil, err
	}
	return result, nil
}

// RecomputeOne recomputes a single derived item when it is stale.
func (e *Engine) RecomputeOne(docID, derivedID string) (*DerivedView, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.ensureArchives(); err != nil {
		return nil, err
	}
	if err := e.loadDoc(docID); err != nil {
		return nil, err
	}
	item, err := e.findDerived(docID, derivedID)
	if err != nil {
		return nil, err
	}
	if !item.Stale && !e.hasVersionDelta(docID, item) {
		return e.viewOf(docID, item), nil
	}
	e.recomputeOne(docID, item)
	if err := e.persistDoc(docID); err != nil {
		return nil, err
	}
	return e.viewOf(docID, item), nil
}

// recomputeOne re-renders content from current text, refreshes basis versions
// and clears the stale diagnostics. Caller holds e.mu.
func (e *Engine) recomputeOne(docID string, item *domain.Derived) {
	if item.Kind == domain.KindTable {
		rows := make([]domain.TableRow, 0, len(item.Content.TableRows))
		for rowIndex, row := range item.Content.TableRows {
			cells := make([]domain.TableCell, 0, len(row.Cells))
			for cellIndex, cell := range row.Cells {
				if rowIndex < len(item.CellSpans) && cellIndex < len(item.CellSpans[rowIndex]) {
					cell.Value = e.spanText(docID, item.CellSpans[rowIndex][cellIndex])
				}
				cells = append(cells, cell)
			}
			rows = append(rows, domain.TableRow{Cells: cells})
		}
		item.Content = domain.Rendered{TableRows: rows}
	} else {
		item.Content = e.render(docID, item)
	}
	item.BasisVersion = e.snapshotVersions(docID, item.Depends)
	item.Stale = false
	item.ChangedDeps = []domain.Span{}
	item.RecomputeCnt++
	item.UpdatedAt = e.timestamp()
}
func (e *Engine) hasVersionDelta(docID string, item *domain.Derived) bool {
	for fragmentID, basis := range item.BasisVersion {
		if e.docs[docID].Fragments[fragmentID].Version != basis {
			return true
		}
	}
	return false
}

func (e *Engine) findDerived(docID, derivedID string) (*domain.Derived, error) {
	for _, item := range e.derived[docID] {
		if item.ID == derivedID {
			return item, nil
		}
	}
	return nil, fmt.Errorf("%w: derived %q", ErrNotFound, derivedID)
}
