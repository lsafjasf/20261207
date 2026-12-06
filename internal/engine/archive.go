package engine

import "ocrfix/internal/domain"

// History returns the deduplicated correction-history archive.
func (e *Engine) History() ([]domain.HistoryRecord, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.ensureArchives(); err != nil {
		return nil, err
	}
	out := make([]domain.HistoryRecord, len(e.history))
	copy(out, e.history)
	return out, nil
}

// Retries returns the deduplicated failed-retry archive.
func (e *Engine) Retries() ([]domain.RetryRecord, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.ensureArchives(); err != nil {
		return nil, err
	}
	out := make([]domain.RetryRecord, len(e.retries))
	copy(out, e.retries)
	return out, nil
}

// ConfusableCandidates exposes the local mock suggestions for a character.
func (e *Engine) ConfusableCandidates(char string) []string {
	return e.conf.Candidates(char)
}
