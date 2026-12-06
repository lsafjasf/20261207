package main

import (
	"fmt"
	"time"
)

// compareConfig checks an AI chart config against a locked snapshot and
// returns one conflict per mismatching item. Conflicts are returned detached
// from the store; the caller assigns ids and persists them.
//
// Hard rule: a legend entry without a backing series is a fabricated legend.
// The system reports it as non-confirmable and never invents a replacement.
func compareConfig(snap *QuerySnapshot, cfg ChartConfig) []Conflict {
	now := time.Now().UTC()
	out := make([]Conflict, 0)

	add := func(item, kind string, expected, actual any, blocking, confirmable bool) {
		out = append(out, Conflict{
			SnapshotID:  snap.ID,
			Item:        item,
			Kind:        kind,
			Expected:    expected,
			Actual:      actual,
			Status:      StatusOpen,
			Blocking:    blocking,
			Confirmable: confirmable,
			CreatedAt:   now,
			UpdatedAt:   now,
		})
	}

	if cfg.Title != snap.Query.Title {
		add(ItemTitle, KindMismatch, snap.Query.Title, cfg.Title, true, true)
	}

	if cfg.Unit != snap.Query.Unit {
		add(ItemUnit, KindMismatch, snap.Query.Unit, cfg.Unit, true, true)
	}

	if !sameTimeWindow(cfg.TimeWindow, snap.Query.TimeWindow) {
		add(ItemTimeWindow, KindMismatch,
			snap.Query.TimeWindow, cfg.TimeWindow, true, true)
	}

	seriesByKey := make(map[string]Series, len(snap.Query.Series))
	for _, s := range snap.Query.Series {
		seriesByKey[s.Key] = s
	}
	candByKey := make(map[string]LegendEntry, len(cfg.Legend))
	for _, entry := range cfg.Legend {
		candByKey[entry.Key] = entry
	}

	// Missing legends: series present in the query but absent from the chart.
	// Reported only — never synthesized.
	for _, series := range snap.Query.Series {
		entry, ok := candByKey[series.Key]
		if !ok {
			add(ItemLegend, KindMissingLegend,
				LegendEntry{Key: series.Key, Label: series.Label}, nil, true, true)
			continue
		}
		if entry.Label != series.Label {
			add(ItemLegend, KindMismatch,
				LegendEntry{Key: series.Key, Label: series.Label}, entry, true, true)
		}
	}

	// Fabricated legends: chart entries with no backing query series. These
	// cannot be confirmed away and block delivery until removed.
	for _, entry := range cfg.Legend {
		if _, ok := seriesByKey[entry.Key]; !ok {
			add(ItemLegend, KindFabricatedLegend,
				nil, entry, true, false)
		}
	}

	return out
}

// createCandidate validates a submitted chart config against a locked
// snapshot and persists a versioned candidate plus its per-item conflicts.
// When supersede is true, older non-delivered candidates of the same query
// are marked superseded; mock replay passes false so every replayed version
// stays on record.
func (s *Store) createCandidate(snap *QuerySnapshot, cfg ChartConfig, source, caller string, supersede bool, now time.Time) (*ChartCandidate, []Conflict, error) {
	var maxVersion int
	for _, c := range s.state.Candidates {
		if c.QueryID == snap.QueryID && c.Version > maxVersion {
			maxVersion = c.Version
		}
	}
	version := maxVersion + 1

	detached := compareConfig(snap, cfg)
	candidate := &ChartCandidate{
		ID:          fmt.Sprintf("cand-%d", s.nextSeq("cand")),
		QueryID:     snap.QueryID,
		SnapshotID:  snap.ID,
		Version:     version,
		Source:      source,
		Config:      cfg,
		Status:      CandidateValidated,
		ConflictIDs: []string{},
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	for i := range detached {
		detached[i].ID = fmt.Sprintf("conf-%d", s.nextSeq("conf"))
		detached[i].CandidateID = candidate.ID
		detached[i].Version = version
		s.state.Conflicts = append(s.state.Conflicts, &detached[i])
		candidate.ConflictIDs = append(candidate.ConflictIDs, detached[i].ID)
	}
	if len(detached) > 0 {
		candidate.Status = CandidateConflicted
	}

	// Older open/draft versions of the same query are superseded on manual
	// submission; their conflicts and manual history stay on record.
	if supersede {
		for _, older := range s.state.Candidates {
			if older.ID != candidate.ID && older.QueryID == candidate.QueryID &&
				older.Status != CandidateDelivered {
				older.Status = CandidateSuperseded
				older.UpdatedAt = now
				for _, cid := range older.ConflictIDs {
					if c := s.conflictByID(cid); c != nil && c.Status == StatusOpen {
						c.Status = StatusSuperseded
						c.UpdatedAt = now
					}
				}
			}
		}
	}

	s.state.Candidates = append(s.state.Candidates, candidate)
	return candidate, detached, nil
}
