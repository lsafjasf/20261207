// Package engine implements the OCR correction core: character-scoped
// corrections, version propagation along text fragments, diagnostics for
// affected downstream content, incremental recompute and JSON archiving.
package engine

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"ocrfix/internal/confusable"
	"ocrfix/internal/domain"
	"ocrfix/internal/store"
)

// Sentinel errors mapped to HTTP status codes by the API layer.
var (
	ErrNotFound   = errors.New("not found")
	ErrConflict   = errors.New("conflict")
	ErrValidation = errors.New("validation failed")
	ErrRange      = errors.New("offset out of range")
	ErrLocked     = errors.New("offset locked")
	ErrUnchanged  = errors.New("no character change")
)

// Engine holds all in-memory state and the JSON archive.
type Engine struct {
	mu             sync.RWMutex
	store          *store.Store
	conf           *confusable.Mock
	docs           map[string]*domain.Document
	derived        map[string][]*domain.Derived
	history        []domain.HistoryRecord
	retries        []domain.RetryRecord
	locks          map[string]domain.Lock
	archivesLoaded bool
	now            func() time.Time
}

// New constructs an engine and lazily prepares its in-memory maps; archives
// are loaded on first use so a fresh data directory works out of the box.
func New(st *store.Store, conf *confusable.Mock) *Engine {
	return &Engine{
		store:   st,
		conf:    conf,
		docs:    map[string]*domain.Document{},
		derived: map[string][]*domain.Derived{},
		locks:   map[string]domain.Lock{},
		now:     time.Now,
	}
}

func (e *Engine) timestamp() string {
	return e.now().UTC().Format(time.RFC3339Nano)
}

// newID returns an unprefixed random hex identifier.
func newID() string {
	var buf [12]byte
	if _, err := rand.Read(buf[:]); err != nil {
		// crypto/rand failing is not recoverable for request handling.
		panic(fmt.Errorf("random id: %w", err))
	}
	return hex.EncodeToString(buf[:])
}

// ensureArchives performs the one-time load of JSON archives into memory.
func (e *Engine) ensureArchives() error {
	if e.locks == nil {
		e.locks = map[string]domain.Lock{}
	}
	if e.history == nil {
		records, err := e.store.LoadHistory()
		if err != nil && !store.IsNotExist(err) {
			return err
		}
		e.history = records
	}
	if e.retries == nil {
		records, err := e.store.LoadRetries()
		if err != nil && !store.IsNotExist(err) {
			return err
		}
		e.retries = records
	}
	if !e.archivesLoaded {
		locks, err := e.store.LoadLocks()
		if err != nil && !store.IsNotExist(err) {
			return err
		}
		for key, lock := range locks {
			e.locks[key] = lock
		}
		e.archivesLoaded = true
	}
	return nil
}

// loadDoc brings a document and its derived items into memory on demand.
func (e *Engine) loadDoc(docID string) error {
	if _, ok := e.docs[docID]; ok {
		return nil
	}
	doc, items, err := e.store.LoadDocument(docID)
	if err != nil {
		if store.IsNotExist(err) {
			return fmt.Errorf("%w: document %s", ErrNotFound, docID)
		}
		return err
	}
	e.docs[docID] = doc
	e.derived[docID] = items
	return nil
}

func lockKey(fragmentID string, offset int) string {
	return fmt.Sprintf("%s#%d", fragmentID, offset)
}

func runesOf(text string) []rune { return []rune(text) }

func stringOf(runes []rune) string { return string(runes) }
