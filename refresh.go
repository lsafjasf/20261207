package main

import (
	"fmt"
	"time"
)

// refreshReport summarizes what a data refresh changed.
type refreshReport struct {
	PreviousSnapshotID     string   `json:"previousSnapshotId"`
	NewSnapshotID          string   `json:"newSnapshotId"`
	ChangedItems           []string `json:"changedItems"`
	UnchangedItems         []string `json:"unchangedItems"`
	InvalidatedConflictIDs []string `json:"invalidatedConflictIds"`
	ResolvedConflictIDs    []string `json:"resolvedConflictIds"`
	StaleCandidateIDs      []string `json:"staleCandidateIds"`
	PreservedConflictIDs   []string `json:"preservedConflictIds"`
}

// refreshSnapshot locks a new payload version for a query and re-evaluates
// existing per-item conflicts. Only annotations whose item hash changed are
// invalidated; confirmations on untouched dimensions stay valid. The system
// never fabricates anything to fill gaps introduced by the refresh.
func (s *Store) refreshSnapshot(req lockRequest, now time.Time) (*refreshReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	previous := s.latestSnapshotLocked(req.QueryID)
	if previous == nil {
		snap, _, err := s.lockSnapshot(req, now)
		if err != nil {
			return nil, err
		}
		return &refreshReport{NewSnapshotID: snap.ID, ChangedItems: []string{}, UnchangedItems: []string{}}, nil
	}
	if err := validatePayload(req.Query); err != nil {
		return nil, err
	}

	changed := []string{}
	unchanged := []string{}
	for _, item := range []string{ItemTitle, ItemUnit, ItemLegend, ItemTimeWindow} {
		newHashes := payloadHashes(req.Query)
		if previous.ItemHashes[item] != newHashes[item] {
			changed = append(changed, item)
		} else {
			unchanged = append(unchanged, item)
		}
	}
	payloadHash := digest(req.Query)
	if previous.QueryHash == payloadHash {
		return &refreshReport{
			PreviousSnapshotID: previous.ID,
			NewSnapshotID:      previous.ID,
			ChangedItems:       []string{},
			UnchangedItems:     unchanged,
		}, nil
	}

	newSnap := &QuerySnapshot{
		ID:         fmt.Sprintf("snap-%d-%s", s.nextSeq("snap"), shortHash(payloadHash)),
		QueryID:    req.QueryID,
		Version:    previous.Version + 1,
		Scenario:   req.Scenario,
		Query:      req.Query,
		QueryHash:  payloadHash,
		LockedAt:   now.UTC(),
		Source:     nonEmpty(req.Source, previous.Source),
		ItemHashes: payloadHashes(req.Query),
	}
	s.state.Snapshots = append(s.state.Snapshots, newSnap)

	report := &refreshReport{
		PreviousSnapshotID:     previous.ID,
		NewSnapshotID:          newSnap.ID,
		ChangedItems:           changed,
		UnchangedItems:         unchanged,
		InvalidatedConflictIDs: []string{},
		ResolvedConflictIDs:    []string{},
		StaleCandidateIDs:      []string{},
		PreservedConflictIDs:   []string{},
	}

	changedSet := map[string]bool{}
	for _, item := range changed {
		changedSet[item] = true
	}

	// Re-evaluate every live conflict against the new payload.
	for _, c := range s.state.Conflicts {
		if c.SnapshotID != previous.ID {
			continue
		}
		if c.Status == StatusResolved {
			continue
		}
		if !changedSet[c.Item] {
			// Dimension untouched by the refresh: keep the human decision.
			if c.Status == StatusConfirmed || c.Status == StatusDisputed {
				report.PreservedConflictIDs = append(report.PreservedConflictIDs, c.ID)
			}
			continue
		}
		// The item changed. Re-run the comparison to see whether the conflict
		// still exists; otherwise resolve it.
		var candCfg ChartConfig
		if cand := s.candidateByID(c.CandidateID); cand != nil {
			candCfg = cand.Config
		}
		stillPresent := conflictStillApplies(c, newSnap, candCfg)
		if stillPresent {
			c.Status = StatusInvalidated
			c.UpdatedAt = now.UTC()
			report.InvalidatedConflictIDs = append(report.InvalidatedConflictIDs, c.ID)
		} else {
			c.Status = StatusResolved
			c.UpdatedAt = now.UTC()
			report.ResolvedConflictIDs = append(report.ResolvedConflictIDs, c.ID)
		}
	}

	// Candidates built on the old snapshot become stale and need re-validation
	// against the new version. Delivered artifacts stay immutable on disk.
	for _, cand := range s.state.Candidates {
		if cand.SnapshotID == previous.ID && cand.Status != CandidateDelivered {
			cand.Status = CandidateStale
			cand.UpdatedAt = now.UTC()
			report.StaleCandidateIDs = append(report.StaleCandidateIDs, cand.ID)
		}
	}

	if err := s.persist(); err != nil {
		return nil, err
	}
	return report, nil
}

// conflictStillApplies re-checks one conflict against the fresh snapshot.
func conflictStillApplies(c *Conflict, newSnap *QuerySnapshot, candCfg ChartConfig) bool {
	detached := compareConfig(newSnap, candCfg)
	for _, d := range detached {
		if d.Item == c.Item && d.Kind == c.Kind {
			return true
		}
	}
	return false
}

func nonEmpty(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
