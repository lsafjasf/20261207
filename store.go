package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// State is the full append-only application state serialized to JSON.
// Snapshots, conflicts and candidates are never deleted, so historical
// snapshots, processing status and versions remain replayable.
type State struct {
	SchemaVersion int               `json:"schemaVersion"`
	Snapshots     []*QuerySnapshot  `json:"snapshots"`
	Candidates    []*ChartCandidate `json:"candidates"`
	Conflicts     []*Conflict       `json:"conflicts"`
	Replays       []*ReplayRun      `json:"replays"`
	Sequences     map[string]int    `json:"sequences"`
}

// Store guards State with an RWMutex and persists every mutation.
type Store struct {
	mu      sync.RWMutex
	path    string
	dropDir string
	state   *State
}

// NewStore opens (or initializes) the JSON state file and the delivery
// directory. Parent directories are created on demand.
func NewStore(statePath, dropDir string) (*Store, error) {
	st := &State{
		SchemaVersion: SchemaVersion,
		Snapshots:     []*QuerySnapshot{},
		Candidates:    []*ChartCandidate{},
		Conflicts:     []*Conflict{},
		Replays:       []*ReplayRun{},
		Sequences:     map[string]int{},
	}
	if b, err := os.ReadFile(statePath); err == nil {
		if err := json.Unmarshal(b, st); err != nil {
			return nil, fmt.Errorf("parse state %s: %w", statePath, err)
		}
		if st.Sequences == nil {
			st.Sequences = map[string]int{}
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if err := os.MkdirAll(dropDir, 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(statePath), 0o755); err != nil {
		return nil, err
	}
	s := &Store{path: statePath, dropDir: dropDir, state: st}
	if err := s.persist(); err != nil {
		return nil, err
	}
	return s, nil
}

// nextSeq returns the next monotonic id counter for a kind. Callers must
// hold the write lock.
func (s *Store) nextSeq(kind string) int {
	s.state.Sequences[kind]++
	return s.state.Sequences[kind]
}

// persist atomically rewrites the state file via a temp file + rename.
// Callers must hold the lock.
func (s *Store) persist() error {
	b, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) snapshotByID(id string) *QuerySnapshot {
	for _, snap := range s.state.Snapshots {
		if snap.ID == id {
			return snap
		}
	}
	return nil
}

func (s *Store) candidateByID(id string) *ChartCandidate {
	for _, c := range s.state.Candidates {
		if c.ID == id {
			return c
		}
	}
	return nil
}

func (s *Store) conflictByID(id string) *Conflict {
	for _, c := range s.state.Conflicts {
		if c.ID == id {
			return c
		}
	}
	return nil
}

// SnapshotView is the browser-facing bundle for one locked query.
type SnapshotView struct {
	Snapshot   *QuerySnapshot    `json:"snapshot"`
	Candidates []*ChartCandidate `json:"candidates"`
	Conflicts  []*Conflict       `json:"conflicts"`
}

// viewLocked assembles a snapshot view; caller holds at least a read lock.
func (s *Store) viewLocked(snap *QuerySnapshot) SnapshotView {
	view := SnapshotView{Snapshot: snap, Candidates: []*ChartCandidate{}, Conflicts: []*Conflict{}}
	for _, c := range s.state.Candidates {
		if c.SnapshotID == snap.ID {
			view.Candidates = append(view.Candidates, c)
		}
	}
	for _, c := range s.state.Conflicts {
		if c.SnapshotID == snap.ID {
			view.Conflicts = append(view.Conflicts, c)
		}
	}
	return view
}
