package prefservice

import (
	"fmt"
	"sync"
	"time"
)

// UpsertOutcome reports what happened when one preference was applied.
type UpsertOutcome struct {
	Applied   bool                 `json:"applied"`
	Reason    string               `json:"reason,omitempty"`
	Stored    *Preference          `json:"stored,omitempty"`
	Conflicts []Conflict           `json:"conflicts,omitempty"`
	Archived  []ArchivedPreference `json:"archived,omitempty"`
	Run       int64                `json:"run"`
	Version   int64                `json:"version"`
}

// Manager owns the preference records, monotonic run/version counters
// and the JSON archive. It is safe for concurrent use.
type Manager struct {
	mu      sync.Mutex
	records map[string]*Preference
	archive *Archive
	run     int64
	version int64
	now     func() time.Time
}

// NewManager constructs a manager. Run/version continue from whatever
// the archive already recorded so numbers are never reused.
func NewManager(archive *Archive) (*Manager, error) {
	doc, err := archive.Load()
	if err != nil {
		return nil, err
	}
	return &Manager{
		records: map[string]*Preference{},
		archive: archive,
		run:     doc.Run,
		version: doc.Version,
		now:     time.Now,
	}, nil
}

// SetClock overrides time lookup, mainly for deterministic tests.
func (m *Manager) SetClock(clock func() time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.now = clock
}

func recordKey(userID string, kind Kind, scope Scope, sessionID string) string {
	return fmt.Sprintf("%s|%s|%s|%s", userID, kind, scope, sessionID)
}

// Snapshot returns a copy of all stored records.
func (m *Manager) Snapshot() []*Preference {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*Preference, 0, len(m.records))
	for _, rec := range m.records {
		copy := *rec
		out = append(out, &copy)
	}
	return out
}

// ResolveUser ranks every candidate of one kind for a user and returns
// the resolution plus conflicts detected against distinct values.
func (m *Manager) ResolveUser(userID string, kind Kind) (Resolution, []Conflict) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var candidates []*Preference
	for _, rec := range m.records {
		if rec.UserID == userID && rec.Kind == kind {
			copy := *rec
			candidates = append(candidates, &copy)
		}
	}
	ranked := Rank(candidates)
	res := Resolution{Kind: kind, Candidates: ranked, Selected: nil}
	if len(ranked) > 0 {
		res.Selected = ranked[0]
	}
	return res, CollectConflicts(kind, ranked, m.run, m.version, m.now())
}

// Apply stores one preference. Session selections never replace
// long-term records; when a long-term record with the same identity is
// superseded, its diff is archived. All conflicts are appended to the
// JSON archive while preserving run number and processing version.
func (m *Manager) Apply(in Preference) (UpsertOutcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := m.now()
	m.run++
	m.version++
	outcome := UpsertOutcome{Run: m.run, Version: m.version}

	doc, err := m.archive.Load()
	if err != nil {
		return UpsertOutcome{}, err
	}

	// A session selection is rejected whenever any long-term record of
	// the same user/kind already exists. It is recorded as a conflict
	// but cannot override the long-term value.
	if in.Source == SourceSession {
		for _, existing := range m.records {
			if existing.UserID != in.UserID || existing.Kind != in.Kind || !isPersistent(existing) {
				continue
			}
			in.ID = recordKey(in.UserID, in.Kind, in.Scope, in.SessionID)
			in.Run, in.Version, in.UpdatedAt = m.run, m.version, now
			ranked := Rank([]*Preference{existing, &in})
			outcome.Applied = false
			outcome.Reason = ConflictReason(ranked[0], ranked[1])
			outcome.Conflicts = CollectConflicts(in.Kind, ranked, m.run, m.version, now)
			doc.Run, doc.Version = m.run, m.version
			doc.Conflicts = append(doc.Conflicts, outcome.Conflicts...)
			if err := m.archive.Save(doc); err != nil {
				return UpsertOutcome{}, err
			}
			return outcome, nil
		}
	}

	key := recordKey(in.UserID, in.Kind, in.Scope, in.SessionID)
	in.Run, in.Version, in.UpdatedAt = m.run, m.version, now
	if in.ID == "" {
		in.ID = key
	}

	old, replaced := m.records[key]
	if replaced {
		outcome.Archived = append(outcome.Archived, ArchivedPreference{
			Record:     old,
			OldValue:   old.Value,
			NewValue:   in.Value,
			Reason:     "same-identity record superseded by newer write",
			Run:        m.run,
			Version:    m.version,
			ArchivedAt: now,
		})
		doc.ArchivedPreferences = append(doc.ArchivedPreferences, outcome.Archived...)
	}

	// Conflicts against every other candidate of the same user/kind are
	// retained, including value disagreements across sources and scopes.
	var peers []*Preference
	for _, existing := range m.records {
		if existing.UserID == in.UserID && existing.Kind == in.Kind && existing.ID != key {
			peers = append(peers, existing)
		}
	}
	peers = append(peers, &in)
	ranked := Rank(peers)
	outcome.Conflicts = CollectConflicts(in.Kind, ranked, m.run, m.version, now)

	stored := in
	m.records[key] = &stored
	outcome.Applied = true
	outcome.Stored = &stored

	doc.Run, doc.Version = m.run, m.version
	doc.Conflicts = append(doc.Conflicts, outcome.Conflicts...)
	if err := m.archive.Save(doc); err != nil {
		return UpsertOutcome{}, err
	}
	return outcome, nil
}

// Run returns the current processing run number.
func (m *Manager) Run() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.run
}

// Version returns the current processing version.
func (m *Manager) Version() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.version
}
