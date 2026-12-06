// Package store persists the change-note workspace as per-table JSON files with
// an in-process RWMutex and atomic temp-file + rename writes.
package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"changenotes/internal/domain"
)

const (
	TableReleases    = "releases"
	TableCommits     = "commits"
	TableIncidents   = "incidents"
	TableRollbacks   = "rollbacks"
	TableParagraphs  = "paragraphs"
	TableWithdrawals = "withdrawals"
	TableSummaries   = "manual_summaries"
	TableSnapshots   = "published_snapshots"
	TableDeliveries  = "deliveries"
	TableEvents      = "audit_events"
)

// State is the full in-memory workspace. Callers must hold the Store lock.
type State struct {
	Releases    []*domain.Release           `json:"releases"`
	Commits     []*domain.Commit            `json:"commits"`
	Incidents   []*domain.Incident          `json:"incidents"`
	Rollbacks   []*domain.Rollback          `json:"rollbacks"`
	Paragraphs  []*domain.Paragraph         `json:"paragraphs"`
	Withdrawals []*domain.Withdrawal        `json:"withdrawals"`
	Summaries   []*domain.ManualSummary     `json:"manual_summaries"`
	Snapshots   []*domain.PublishedSnapshot `json:"published_snapshots"`
	Deliveries  []*domain.Delivery          `json:"deliveries"`
	Events      []*domain.AuditEvent        `json:"audit_events"`
}

type Store struct {
	dir      string
	tables   string
	delivDir string
	mu       sync.RWMutex
	state    State
	counters map[string]int
}

// Open opens (or creates) the JSON store rooted at dir.
func Open(dir string) (*Store, error) {
	s := &Store{
		dir:      dir,
		tables:   filepath.Join(dir, "tables"),
		delivDir: filepath.Join(dir, "deliveries"),
		counters: map[string]int{},
	}
	if err := os.MkdirAll(s.tables, 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(s.delivDir, 0o755); err != nil {
		return nil, err
	}
	s.state = State{
		Releases:    []*domain.Release{},
		Commits:     []*domain.Commit{},
		Incidents:   []*domain.Incident{},
		Rollbacks:   []*domain.Rollback{},
		Paragraphs:  []*domain.Paragraph{},
		Withdrawals: []*domain.Withdrawal{},
		Summaries:   []*domain.ManualSummary{},
		Snapshots:   []*domain.PublishedSnapshot{},
		Deliveries:  []*domain.Delivery{},
		Events:      []*domain.AuditEvent{},
	}
	for _, table := range []string{
		TableReleases, TableCommits, TableIncidents, TableRollbacks,
		TableParagraphs, TableWithdrawals, TableSummaries, TableSnapshots,
		TableDeliveries, TableEvents,
	} {
		if err := s.loadTable(table); err != nil {
			return nil, fmt.Errorf("load %s: %w", table, err)
		}
	}
	if err := s.loadCounters(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Dir() string { return s.dir }

func (s *Store) Lock()    { s.mu.Lock() }
func (s *Store) Unlock()  { s.mu.Unlock() }
func (s *Store) RLock()   { s.mu.RLock() }
func (s *Store) RUnlock() { s.mu.RUnlock() }

// State returns the mutable state; valid while the lock is held.
func (s *Store) State() *State { return &s.state }

func (s *Store) tablePath(table string) string {
	return filepath.Join(s.tables, table+".json")
}

func (s *Store) loadTable(table string) error {
	data, err := os.ReadFile(s.tablePath(table))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	switch table {
	case TableReleases:
		return json.Unmarshal(data, &s.state.Releases)
	case TableCommits:
		return json.Unmarshal(data, &s.state.Commits)
	case TableIncidents:
		return json.Unmarshal(data, &s.state.Incidents)
	case TableRollbacks:
		return json.Unmarshal(data, &s.state.Rollbacks)
	case TableParagraphs:
		return json.Unmarshal(data, &s.state.Paragraphs)
	case TableWithdrawals:
		return json.Unmarshal(data, &s.state.Withdrawals)
	case TableSummaries:
		return json.Unmarshal(data, &s.state.Summaries)
	case TableSnapshots:
		return json.Unmarshal(data, &s.state.Snapshots)
	case TableDeliveries:
		return json.Unmarshal(data, &s.state.Deliveries)
	case TableEvents:
		return json.Unmarshal(data, &s.state.Events)
	default:
		return fmt.Errorf("unknown table %q", table)
	}
}

// PersistLocked atomically writes one table. Caller must hold the write lock.
func (s *Store) PersistLocked(table string) error {
	var v any
	switch table {
	case TableReleases:
		v = s.state.Releases
	case TableCommits:
		v = s.state.Commits
	case TableIncidents:
		v = s.state.Incidents
	case TableRollbacks:
		v = s.state.Rollbacks
	case TableParagraphs:
		v = s.state.Paragraphs
	case TableWithdrawals:
		v = s.state.Withdrawals
	case TableSummaries:
		v = s.state.Summaries
	case TableSnapshots:
		v = s.state.Snapshots
	case TableDeliveries:
		v = s.state.Deliveries
	case TableEvents:
		v = s.state.Events
	default:
		return fmt.Errorf("unknown table %q", table)
	}
	return atomicWriteJSON(s.tablePath(table), v)
}

// NextIDLocked returns a process-unique sequential ID with the given prefix.
// Caller must hold the write lock.
func (s *Store) NextIDLocked(prefix string) string {
	s.counters[prefix]++
	_ = atomicWriteJSON(filepath.Join(s.tables, "counters.json"), s.counters)
	return fmt.Sprintf("%s-%04d", prefix, s.counters[prefix])
}

func (s *Store) loadCounters() error {
	data, err := os.ReadFile(filepath.Join(s.tables, "counters.json"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(data, &s.counters)
}

// DeliveryPath returns the canonical delivery JSON path for a release version.
func (s *Store) DeliveryPath(version string) string {
	return filepath.Join(s.delivDir, "change-notes-"+version+".json")
}

// LatestDeliveryPath is the stable, version-independent delivery file name.
func (s *Store) LatestDeliveryPath() string {
	return filepath.Join(s.delivDir, "change-notes.json")
}

// WriteDeliveryJSON atomically writes the delivered change-note document and
// returns its path.
func (s *Store) WriteDeliveryJSON(d *domain.Delivery) (string, error) {
	path := s.DeliveryPath(d.ReleaseVersion)
	if err := atomicWriteJSON(path, d); err != nil {
		return "", err
	}
	return path, nil
}

// WriteLatestDeliveryJSON mirrors the newest delivery document at the stable
// change-notes.json path for file-based consumers.
func (s *Store) WriteLatestDeliveryJSON(d *domain.Delivery) error {
	return atomicWriteJSON(s.LatestDeliveryPath(), d)
}

func atomicWriteJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
