package main

import (
	"errors"
	"fmt"
	"time"
)

var (
	ErrBatchNotFound     = errors.New("batch not found")
	ErrItemNotInBatch    = errors.New("detection not in batch")
	ErrDetectionNotFound = errors.New("detection not found")
	ErrDetectionStale    = errors.New("detection coordinates invalidated by drawing replacement")
	ErrExportBlocked     = errors.New("export blocked by merged-cell anomaly")
)

// CreateBatch groups pending, non-stale detections into a review batch.
func (s *Store) CreateBatch(detectionIDs []string) (Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := &Batch{ID: s.nextID("batch"), CreatedAt: time.Now()}
	for _, id := range detectionIDs {
		d, ok := s.detections[id]
		if !ok {
			return Batch{}, fmt.Errorf("%w: %s", ErrDetectionNotFound, id)
		}
		if d.Stale {
			return Batch{}, fmt.Errorf("%w: %s", ErrDetectionStale, id)
		}
		d.BatchID = b.ID
		b.Items = append(b.Items, BatchItem{DetectionID: id, Status: d.Status})
	}
	s.batches[b.ID] = b
	return *b, nil
}

func (s *Store) GetBatch(id string) (Batch, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.batches[id]
	if !ok {
		return Batch{}, false
	}
	return *b, true
}

// reviewItem applies a per-item confirm/correct decision inside a batch.
func (s *Store) reviewItem(batchID, detectionID string, apply func(d *Detection)) (Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.batches[batchID]
	if !ok {
		return Batch{}, ErrBatchNotFound
	}
	idx := -1
	for i, it := range b.Items {
		if it.DetectionID == detectionID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Batch{}, ErrItemNotInBatch
	}
	d := s.detections[detectionID]
	if d.Stale {
		return Batch{}, ErrDetectionStale
	}
	apply(d)
	now := time.Now()
	b.Items[idx].Status = d.Status
	b.Items[idx].ReviewedAt = &now
	b.Done = true
	for _, it := range b.Items {
		if it.Status == StatusPending {
			b.Done = false
			break
		}
	}
	return *b, nil
}

// ConfirmItem accepts the recognized category for one batch item.
func (s *Store) ConfirmItem(batchID, detectionID string) (Batch, error) {
	return s.reviewItem(batchID, detectionID, func(d *Detection) {
		d.Status = StatusConfirmed
	})
}

// CorrectItem overrides the category for one batch item.
func (s *Store) CorrectItem(batchID, detectionID string, cat Category) (Batch, error) {
	return s.reviewItem(batchID, detectionID, func(d *Detection) {
		d.Category = cat
		d.Status = StatusCorrected
	})
}

// --- legend ---

// cellKey identifies a legend cell: entries sharing style and label occupy
// the same cell and are deduplicated into one row.
func cellKey(style, label string) string {
	return style + "|" + label
}

// AddManualLegend appends manual legend entries (not yet merged).
func (s *Store) AddManualLegend(entries []LegendEntry) []LegendEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range entries {
		e.Source = SourceManual
		if e.Key == "" {
			e.Key = cellKey(e.Style, e.Label)
		}
		s.legend = append(s.legend, e)
	}
	return append([]LegendEntry(nil), s.legend...)
}

// ParsedLegend builds parsed legend entries from confirmed/corrected
// detections, one row per distinct (category, style).
func (s *Store) ParsedLegend() []LegendEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.parsedLegendLocked()
}

// MergeLegend folds parsed rows into the manual legend, removing
// duplicates by key, and persists the result to legend.json.
func (s *Store) MergeLegend() ([]LegendEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	merged := map[string]*LegendEntry{}
	var order []string
	for _, e := range s.legend {
		e.Key = cellKey(e.Style, e.Label)
		if existing, dup := merged[e.Key]; dup {
			// Duplicate: fold into the existing cell; a category
			// disagreement is a merged-cell anomaly.
			existing.MergedRows = append(existing.MergedRows, e.Key)
			if existing.Category != e.Category {
				existing.MergedRows = append(existing.MergedRows, "conflict:"+e.Key)
			}
			continue
		}
		cp := e
		merged[e.Key] = &cp
		order = append(order, e.Key)
	}
	for _, e := range s.parsedLegendLocked() {
		if existing, ok := merged[e.Key]; ok {
			// Duplicate: fold the parsed row into the existing entry.
			existing.MergedRows = append(existing.MergedRows, e.Key)
			if existing.Category != e.Category {
				existing.MergedRows = append(existing.MergedRows, "conflict:"+e.Key)
			}
			continue
		}
		cp := e
		merged[e.Key] = &cp
		order = append(order, e.Key)
	}
	out := make([]LegendEntry, 0, len(order))
	for _, k := range order {
		out = append(out, *merged[k])
	}
	s.legend = out
	if err := s.saveLegendLocked(); err != nil {
		return nil, err
	}
	return append([]LegendEntry(nil), out...), nil
}

func (s *Store) parsedLegendLocked() []LegendEntry {
	seen := map[string]bool{}
	var out []LegendEntry
	for _, d := range s.detections {
		if d.Status == StatusPending || d.Category == CategoryUnclassified {
			continue
		}
		key := cellKey(d.Features.Style, string(d.Category))
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, LegendEntry{
			Key:      key,
			Category: d.Category,
			Label:    string(d.Category),
			Style:    d.Features.Style,
			Source:   SourceParsed,
		})
	}
	return out
}

func (s *Store) Legend() []LegendEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]LegendEntry(nil), s.legend...)
}

// --- export ---

// mergedCellAnomalies finds legend entries whose merged rows disagree on
// category — the merged-cell anomaly that blocks automatic export.
func mergedCellAnomalies(entries []LegendEntry) []FailureRecord {
	var failures []FailureRecord
	for _, e := range entries {
		for _, row := range e.MergedRows {
			if len(row) > 9 && row[:9] == "conflict:" {
				failures = append(failures, FailureRecord{
					EntryKey: e.Key,
					Reason:   fmt.Sprintf("merged cell category conflict with row %s", row[9:]),
				})
			}
		}
	}
	return failures
}

// Export writes the unified legend to disk. Any merged-cell anomaly blocks
// the automatic export; the attempt is recorded with its run number and
// failure records so they can be checked afterwards.
func (s *Store) Export() (ExportRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	run := ExportRun{
		RunNumber: len(s.runs) + 1,
		StartedAt: time.Now(),
	}
	failures := mergedCellAnomalies(s.legend)
	if len(failures) > 0 {
		run.Blocked = true
		run.Failures = failures
		s.runs = append(s.runs, run)
		if err := s.saveRunsLocked(); err != nil {
			return run, err
		}
		return run, ErrExportBlocked
	}
	if err := s.saveLegendLocked(); err != nil {
		return run, err
	}
	s.runs = append(s.runs, run)
	if err := s.saveRunsLocked(); err != nil {
		return run, err
	}
	return run, nil
}

func (s *Store) Runs() []ExportRun {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]ExportRun(nil), s.runs...)
}
