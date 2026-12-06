package engine

import (
	"errors"
	"fmt"

	"ocrfix/internal/domain"
)

// Retry reason codes stored in the failed-retry archive.
const (
	ReasonValidation = "validation"
	ReasonRange      = "offset_out_of_range"
	ReasonLocked     = "locked"
	ReasonUnchanged  = "unchanged"
	ReasonNotFound   = "not_found"
)

// CorrectionInput requests a single-character fix on a fragment.
type CorrectionInput struct {
	FragmentID string `json:"fragment_id"`
	Offset     int    `json:"offset"`
	NewChar    string `json:"new_char"`
	Source     string `json:"source"`
}

// AffectedItem marks downstream content whose dependency span covers the
// corrected character; it carries the diagnostics kept until recompute.
type AffectedItem struct {
	DerivedID   string        `json:"derived_id"`
	Kind        string        `json:"kind"`
	Title       string        `json:"title"`
	Stale       bool          `json:"stale"`
	ChangedDeps []domain.Span `json:"changed_deps"`
}

// CorrectionResult reports the applied change and all affected downstream items.
type CorrectionResult struct {
	Change             domain.Change  `json:"change"`
	AffectedDownstream []AffectedItem `json:"affected_downstream"`
	HistoryDuplicate   bool           `json:"history_duplicate"`
	ConfusableOptions  []string       `json:"confusable_options"`
}

// ErrorDetail describes one failed batch item.
type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Reason  string `json:"reason"`
}

// BatchItemResult is the per-item outcome in a batch.
type BatchItemResult struct {
	Index  int               `json:"index"`
	OK     bool              `json:"ok"`
	Error  *ErrorDetail      `json:"error,omitempty"`
	Result *CorrectionResult `json:"result,omitempty"`
}

// BatchResult is the response of a batch correction. Failed items never undo
// already applied ones.
type BatchResult struct {
	BatchID string            `json:"batch_id"`
	Applied int               `json:"applied"`
	Failed  int               `json:"failed"`
	Items   []BatchItemResult `json:"items"`
}

// ApplyCorrection validates and applies one character correction, bumps the
// fragment version, propagates the change along dependency spans and appends
// the change to the deduplicated history archive.
func (e *Engine) ApplyCorrection(docID string, in CorrectionInput) (*CorrectionResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.ensureArchives(); err != nil {
		return nil, err
	}
	if err := e.loadDoc(docID); err != nil {
		return nil, err
	}
	frag, ok := e.docs[docID].Fragments[in.FragmentID]
	if !ok {
		err := fmt.Errorf("%w: fragment %q", ErrNotFound, in.FragmentID)
		e.recordRetry(docID, in, "", ReasonNotFound, err)
		_ = e.store.SaveRetries(e.retries)
		return nil, err
	}
	runes := runesOf(frag.Text)
	if len(runesOf(in.NewChar)) != 1 {
		err := fmt.Errorf("%w: new_char must be exactly one rune", ErrValidation)
		e.recordRetry(docID, in, safeRune(frag, in.Offset), ReasonValidation, err)
		_ = e.store.SaveRetries(e.retries)
		return nil, err
	}
	if in.Offset < 0 || in.Offset >= len(runes) {
		err := fmt.Errorf("%w: offset %d in fragment %q", ErrRange, in.Offset, in.FragmentID)
		e.recordRetry(docID, in, "", ReasonRange, err)
		_ = e.store.SaveRetries(e.retries)
		return nil, err
	}
	oldChar := string(runes[in.Offset])
	if oldChar == in.NewChar {
		err := fmt.Errorf("%w: character at offset %d is already %q", ErrUnchanged, in.Offset, in.NewChar)
		e.recordRetry(docID, in, oldChar, ReasonUnchanged, err)
		_ = e.store.SaveRetries(e.retries)
		return nil, err
	}
	if lock, locked := e.locks[lockKey(in.FragmentID, in.Offset)]; locked && lock.Value != in.NewChar {
		err := fmt.Errorf("%w: offset %d is locked to %q", ErrLocked, in.Offset, lock.Value)
		e.recordRetry(docID, in, oldChar, ReasonLocked, err)
		_ = e.store.SaveRetries(e.retries)
		return nil, err
	}

	runes[in.Offset] = runesOf(in.NewChar)[0]
	frag.Text = stringOf(runes)
	frag.Version++
	frag.UpdatedAt = e.timestamp()
	e.docs[docID].UpdatedAt = frag.UpdatedAt

	change := domain.Change{
		FragmentID: in.FragmentID,
		Offset:     in.Offset,
		OldChar:    oldChar,
		NewChar:    in.NewChar,
		Version:    frag.Version,
		At:         frag.UpdatedAt,
	}
	duplicate := e.appendHistory(change)
	affected := e.propagate(docID, in.FragmentID, in.Offset)

	if err := e.persistDoc(docID); err != nil {
		return nil, err
	}
	if err := e.store.SaveHistory(e.history); err != nil {
		return nil, err
	}
	return &CorrectionResult{
		Change:             change,
		AffectedDownstream: affected,
		HistoryDuplicate:   duplicate,
		ConfusableOptions:  e.conf.Candidates(oldChar),
	}, nil
}

// safeRune returns the rune at offset or an empty string when out of range.
func safeRune(frag *domain.Fragment, offset int) string {
	runes := runesOf(frag.Text)
	if offset < 0 || offset >= len(runes) {
		return ""
	}
	return string(runes[offset])
}

// appendHistory adds a change or merges it into an existing identical record.
func (e *Engine) appendHistory(change domain.Change) bool {
	for i := range e.history {
		rec := &e.history[i]
		if rec.FragmentID == change.FragmentID && rec.Offset == change.Offset &&
			rec.OldChar == change.OldChar && rec.NewChar == change.NewChar {
			rec.Occurrences++
			rec.LastAt = change.At
			return true
		}
	}
	e.history = append(e.history, domain.HistoryRecord{
		FragmentID:  change.FragmentID,
		Offset:      change.Offset,
		OldChar:     change.OldChar,
		NewChar:     change.NewChar,
		Occurrences: 1,
		FirstAt:     change.At,
		LastAt:      change.At,
	})
	return false
}

// recordRetry merges a failed attempt into the deduplicated retry archive.
func (e *Engine) recordRetry(_ string, in CorrectionInput, oldChar, reason string, cause error) {
	for i := range e.retries {
		rec := &e.retries[i]
		if rec.FragmentID == in.FragmentID && rec.Offset == in.Offset &&
			rec.OldChar == oldChar && rec.NewChar == in.NewChar && rec.Reason == reason {
			rec.Retries++
			rec.LastAt = e.timestamp()
			return
		}
	}
	e.retries = append(e.retries, domain.RetryRecord{
		FragmentID: in.FragmentID,
		Offset:     in.Offset,
		OldChar:    oldChar,
		NewChar:    in.NewChar,
		Reason:     reason,
		Retries:    1,
		FirstAt:    e.timestamp(),
		LastAt:     e.timestamp(),
	})
}

// propagate marks every derived item depending on the changed fragment
// offset as stale and records the affected dependency spans as diagnostics.
func (e *Engine) propagate(docID, fragmentID string, offset int) []AffectedItem {
	var affected []AffectedItem
	for _, item := range e.derived[docID] {
		var changed []domain.Span
		for _, span := range item.Depends {
			if span.FragmentID != fragmentID || offset < span.Start || offset >= span.End {
				continue
			}
			if !containsSpan(item.ChangedDeps, span) {
				item.ChangedDeps = append(item.ChangedDeps, span)
			}
			if !containsSpan(changed, span) {
				changed = append(changed, span)
			}
		}
		if len(changed) == 0 {
			continue
		}
		item.Stale = true
		item.UpdatedAt = e.timestamp()
		affected = append(affected, AffectedItem{
			DerivedID:   item.ID,
			Kind:        item.Kind,
			Title:       item.Title,
			Stale:       true,
			ChangedDeps: changed,
		})
	}
	return affected
}

func containsSpan(spans []domain.Span, target domain.Span) bool {
	for _, span := range spans {
		if span == target {
			return true
		}
	}
	return false
}

// ApplyBatch applies corrections sequentially. Each item is validated and
// persisted independently: a later failure never rolls back earlier successes.
func (e *Engine) ApplyBatch(docID string, inputs []CorrectionInput) (*BatchResult, error) {
	result := &BatchResult{BatchID: "batch-" + newID()}
	if len(inputs) == 0 {
		return nil, fmt.Errorf("%w: corrections list is empty", ErrValidation)
	}
	for index, in := range inputs {
		outcome, err := e.ApplyCorrection(docID, in)
		entry := BatchItemResult{Index: index}
		if err != nil {
			entry.OK = false
			entry.Error = &ErrorDetail{
				Code:    errorCode(err),
				Message: err.Error(),
				Reason:  retryReason(err),
			}
			result.Failed++
		} else {
			entry.OK = true
			entry.Result = outcome
			result.Applied++
		}
		result.Items = append(result.Items, entry)
	}
	return result, nil
}

func errorCode(err error) string {
	switch {
	case errors.Is(err, ErrNotFound):
		return "not_found"
	case errors.Is(err, ErrConflict):
		return "conflict"
	case errors.Is(err, ErrValidation):
		return "validation"
	case errors.Is(err, ErrRange):
		return "out_of_range"
	case errors.Is(err, ErrLocked):
		return "locked"
	case errors.Is(err, ErrUnchanged):
		return "unchanged"
	default:
		return "error"
	}
}

func retryReason(err error) string {
	switch {
	case errors.Is(err, ErrNotFound):
		return ReasonNotFound
	case errors.Is(err, ErrValidation):
		return ReasonValidation
	case errors.Is(err, ErrRange):
		return ReasonRange
	case errors.Is(err, ErrLocked):
		return ReasonLocked
	case errors.Is(err, ErrUnchanged):
		return ReasonUnchanged
	default:
		return "error"
	}
}
