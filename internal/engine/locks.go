package engine

import (
	"fmt"
	"sort"

	"ocrfix/internal/domain"
)

// LockInput freezes the canonical value at one fragment offset.
type LockInput struct {
	FragmentID string `json:"fragment_id"`
	Offset     int    `json:"offset"`
	Reason     string `json:"reason"`
}

// CreateLock locks the current character at an offset. Re-locking the same
// offset with the same value is idempotent; conflicting locks are rejected.
func (e *Engine) CreateLock(docID string, in LockInput) (*domain.Lock, error) {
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
		return nil, fmt.Errorf("%w: fragment %q", ErrNotFound, in.FragmentID)
	}
	runes := runesOf(frag.Text)
	if in.Offset < 0 || in.Offset >= len(runes) {
		return nil, fmt.Errorf("%w: offset %d in fragment %q", ErrRange, in.Offset, in.FragmentID)
	}
	key := lockKey(in.FragmentID, in.Offset)
	value := string(runes[in.Offset])
	if existing, ok := e.locks[key]; ok {
		if existing.Value != value {
			return nil, fmt.Errorf("%w: offset %d already locked to %q", ErrConflict, in.Offset, existing.Value)
		}
		existing.Reason = in.Reason
		e.locks[key] = existing
		return &existing, e.store.SaveLocks(e.locks)
	}
	lock := domain.Lock{
		FragmentID: in.FragmentID,
		Offset:     in.Offset,
		Value:      value,
		Reason:     in.Reason,
		At:         e.timestamp(),
	}
	e.locks[key] = lock
	if err := e.store.SaveLocks(e.locks); err != nil {
		return nil, err
	}
	return &lock, nil
}

// DeleteLock releases a locked offset.
func (e *Engine) DeleteLock(docID, fragmentID string, offset int) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.ensureArchives(); err != nil {
		return err
	}
	if err := e.loadDoc(docID); err != nil {
		return err
	}
	key := lockKey(fragmentID, offset)
	if _, ok := e.locks[key]; !ok {
		return fmt.Errorf("%w: lock %s", ErrNotFound, key)
	}
	delete(e.locks, key)
	return e.store.SaveLocks(e.locks)
}

// ListLocks returns all locks in a stable order.
func (e *Engine) ListLocks(docID string) ([]domain.Lock, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.ensureArchives(); err != nil {
		return nil, err
	}
	if err := e.loadDoc(docID); err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(e.locks))
	doc := e.docs[docID]
	for key, lock := range e.locks {
		if _, ok := doc.Fragments[lock.FragmentID]; ok {
			keys = append(keys, key)
		}
	}
	// Locks are global but listing is scoped to the document's fragments.
	sort.Strings(keys)
	out := make([]domain.Lock, 0, len(keys))
	for _, key := range keys {
		out = append(out, e.locks[key])
	}
	return out, nil
}
