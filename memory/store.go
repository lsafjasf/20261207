package memory

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

// Validation errors returned by Put.
var (
	ErrEvidenceRequired  = errors.New("execution entries require run evidence")
	ErrRetentionRequired = errors.New("execution entries require a retention period")
	ErrNoSuchEntry       = errors.New("no such entry")
	ErrPermanentEntry    = errors.New("long-term preferences have no expiry to extend")
)

// countdown tracks a scheduled cleanup pass for one task. It can be
// paused (user interrupt) and resumed with the remaining duration.
type countdown struct {
	remaining time.Duration
	deadline  time.Time
	timer     *time.Timer
	paused    bool
}

// Store is a concurrency-safe in-memory context store.
type Store struct {
	mu      sync.Mutex
	entries map[string]*Entry
	leases  map[string]*Lease
	timers  map[string]*countdown
	tasks   map[string]bool
	events  []Event

	perms PermissionChecker
	arch  *Archiver
	now   func() time.Time
}

// NewStore builds a Store. perms may be nil (all checks fail) and arch
// may be nil (records are not persisted).
func NewStore(perms PermissionChecker, arch *Archiver) *Store {
	return &Store{
		entries: make(map[string]*Entry),
		leases:  make(map[string]*Lease),
		timers:  make(map[string]*countdown),
		tasks:   make(map[string]bool),
		perms:   perms,
		arch:    arch,
		now:     time.Now,
	}
}

// Put validates and stores an entry. Executions must carry run
// evidence and a retention period; their expiry is derived from it.
// Preferences are permanent. Drafts receive their expiry when the
// owning task ends and the cleanup countdown starts.
func (s *Store) Put(e Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	e.CreatedAt = now
	switch e.Kind {
	case KindExecution:
		if e.Evidence == "" {
			return ErrEvidenceRequired
		}
		if e.Retention <= 0 {
			return ErrRetentionRequired
		}
		e.ExpiresAt = now.Add(e.Retention)
	case KindPreference:
		e.ExpiresAt = time.Time{}
	case KindDraft:
		// expiry assigned at task end
	default:
		return fmt.Errorf("unknown entry kind %q", e.Kind)
	}
	s.entries[e.ID] = &e
	if e.Kind != KindPreference && s.tasks[e.TaskID] {
		s.scheduleLocked(e.TaskID)
	}
	return nil
}

// Get returns a copy of an entry.
func (s *Store) Get(id string) (Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[id]
	if !ok {
		return Entry{}, false
	}
	return *e, true
}

// List returns entries of a task ordered by ID.
func (s *Store) List(taskID string) []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Entry
	for _, e := range s.entries {
		if e.TaskID == taskID {
			out = append(out, *e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Extend applies an approved extension request to a temporary entry,
// moving its expiry out by add. Preferences cannot be extended (they
// never expire). The request is archived as an ExtensionRecord.
func (s *Store) Extend(actor, entryID string, add time.Duration) (ExtensionRecord, error) {
	if err := RequireRole(s.perms, actor, RoleOperator); err != nil {
		return ExtensionRecord{}, err
	}
	if add <= 0 {
		return ExtensionRecord{}, errors.New("extension must be positive")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[entryID]
	if !ok {
		return ExtensionRecord{}, ErrNoSuchEntry
	}
	if e.Kind == KindPreference {
		return ExtensionRecord{}, ErrPermanentEntry
	}
	rec := ExtensionRecord{
		EntryID:     e.ID,
		TaskID:      e.TaskID,
		RequestedBy: actor,
		Added:       add,
		OldExpiry:   e.ExpiresAt,
		NewExpiry:   e.ExpiresAt.Add(add),
		At:          s.now(),
	}
	e.ExpiresAt = rec.NewExpiry
	if s.tasks[e.TaskID] {
		s.scheduleLocked(e.TaskID)
	}
	s.events = append(s.events, Event{
		Type: "renewal", TaskID: e.TaskID, At: rec.At,
		Detail: fmt.Sprintf("entry %s extended by %s", e.ID, add),
	})
	if s.arch != nil {
		if err := s.arch.LogExtension(rec); err != nil {
			return ExtensionRecord{}, err
		}
	}
	return rec, nil
}

// Events returns a copy of the recorded lifecycle events.
func (s *Store) Events() []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Event(nil), s.events...)
}
