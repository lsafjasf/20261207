package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// confirmRequest is the human decision payload for one conflict item.
type confirmRequest struct {
	Caller   string `json:"caller"`
	Decision string `json:"decision"` // confirmed | disputed
	Note     string `json:"note"`
}

// confirmConflict records a per-item human decision. Fabricated legends are
// never confirmable: a chart entry with no query series must be removed.
func (s *Store) confirmConflict(conflictID string, req confirmRequest, now time.Time) (*Conflict, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.conflictByID(conflictID)
	if c == nil {
		return nil, fmt.Errorf("conflict %q not found", conflictID)
	}
	if !c.Confirmable {
		return nil, fmt.Errorf("conflict %s is not confirmable (kind=%s): remove the unsupported item instead", c.ID, c.Kind)
	}
	if req.Decision != StatusConfirmed && req.Decision != StatusDisputed {
		return nil, fmt.Errorf("decision must be %q or %q", StatusConfirmed, StatusDisputed)
	}
	if c.Status == StatusInvalidated {
		return nil, fmt.Errorf("conflict %s was invalidated by a data refresh; re-check it on the latest snapshot", c.ID)
	}
	if c.Status == StatusResolved || c.Status == StatusSuperseded {
		return nil, fmt.Errorf("conflict %s is %s and cannot be confirmed", c.ID, c.Status)
	}
	decision := ManualConfirmation{
		Caller:     req.Caller,
		Decision:   req.Decision,
		Note:       req.Note,
		SnapshotID: c.SnapshotID,
		At:         now.UTC(),
	}
	if c.Manual != nil {
		c.History = append(c.History, *c.Manual)
	}
	c.Manual = &decision
	c.Status = req.Decision
	c.UpdatedAt = now.UTC()

	if cand := s.candidateByID(c.CandidateID); cand != nil {
		cand.UpdatedAt = now.UTC()
	}
	if err := s.persist(); err != nil {
		return nil, err
	}
	return c, nil
}

// latestSnapshotLocked returns the highest-version snapshot of a query.
func (s *Store) latestSnapshotLocked(queryID string) *QuerySnapshot {
	var latest *QuerySnapshot
	for _, snap := range s.state.Snapshots {
		if snap.QueryID == queryID && (latest == nil || snap.Version > latest.Version) {
			latest = snap
		}
	}
	return latest
}

// validationReport explains why a candidate can or cannot be delivered.
type validationReport struct {
	Candidate         *ChartCandidate `json:"candidate"`
	LatestSnapshotID  string          `json:"latestSnapshotId"`
	SnapshotFresh     bool            `json:"snapshotFresh"`
	OpenBlocking      []string        `json:"openBlockingConflictIds"`
	Disputed          []string        `json:"disputedConflictIds"`
	FabricatedLegends []string        `json:"fabricatedLegendConflictIds"`
	Valid             bool            `json:"valid"`
}

// validateCandidate re-checks a candidate against its locked snapshot and the
// current snapshot version. Validation is version-bound: a refresh that
// produces a newer snapshot forces re-validation.
func (s *Store) validateCandidate(candidateID string, now time.Time) (*validationReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cand := s.candidateByID(candidateID)
	if cand == nil {
		return nil, fmt.Errorf("candidate %q not found", candidateID)
	}
	if cand.Status == CandidateDelivered {
		return nil, fmt.Errorf("candidate %s is already delivered", cand.ID)
	}
	latest := s.latestSnapshotLocked(cand.QueryID)
	report := &validationReport{
		Candidate:         cand,
		LatestSnapshotID:  latest.ID,
		SnapshotFresh:     latest.ID == cand.SnapshotID,
		OpenBlocking:      []string{},
		Disputed:          []string{},
		FabricatedLegends: []string{},
	}
	for _, cid := range cand.ConflictIDs {
		c := s.conflictByID(cid)
		if c == nil {
			continue
		}
		switch {
		case c.Kind == KindFabricatedLegend && c.Status != StatusResolved:
			report.FabricatedLegends = append(report.FabricatedLegends, c.ID)
		case c.Status == StatusDisputed:
			report.Disputed = append(report.Disputed, c.ID)
		case c.Status == StatusOpen || c.Status == StatusInvalidated:
			report.OpenBlocking = append(report.OpenBlocking, c.ID)
		}
	}
	report.Valid = report.SnapshotFresh &&
		len(report.OpenBlocking) == 0 &&
		len(report.Disputed) == 0 &&
		len(report.FabricatedLegends) == 0

	if report.Valid {
		cand.Status = CandidateValidated
		cand.ValidatedAt = &now
	} else if !report.SnapshotFresh {
		cand.Status = CandidateStale
	}
	cand.UpdatedAt = now.UTC()
	if err := s.persist(); err != nil {
		return nil, err
	}
	return report, nil
}

// deliveredChart is the JSON document written to the delivery directory.
type deliveredChart struct {
	SchemaVersion   int          `json:"schemaVersion"`
	CandidateID     string       `json:"candidateId"`
	QueryID         string       `json:"queryId"`
	SnapshotID      string       `json:"snapshotId"`
	SnapshotVersion int          `json:"snapshotVersion"`
	Version         int          `json:"version"`
	Chart           ChartConfig  `json:"chart"`
	LockedQuery     QueryPayload `json:"lockedQuery"`
	Resolutions     []*Conflict  `json:"resolutions"`
	DeliveredAt     time.Time    `json:"deliveredAt"`
	Caller          string       `json:"caller"`
}

// deliverCandidate writes a validated, version-fresh chart to a JSON file.
// The file write is atomic; the candidate only flips to delivered after the
// file is durably in place.
func (s *Store) deliverCandidate(candidateID, caller string, now time.Time) (*Delivery, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cand := s.candidateByID(candidateID)
	if cand == nil {
		return nil, fmt.Errorf("candidate %q not found", candidateID)
	}
	if cand.Status != CandidateValidated {
		return nil, fmt.Errorf("candidate %s is %s; validate it before delivery", cand.ID, cand.Status)
	}
	snap := s.snapshotByID(cand.SnapshotID)
	if snap == nil {
		return nil, fmt.Errorf("snapshot %q not found", cand.SnapshotID)
	}
	if latest := s.latestSnapshotLocked(cand.QueryID); latest.ID != snap.ID {
		cand.Status = CandidateStale
		_ = s.persist()
		return nil, fmt.Errorf("snapshot version moved to %s; re-validate against the latest snapshot", latest.ID)
	}

	resolutions := make([]*Conflict, 0, len(cand.ConflictIDs))
	for _, cid := range cand.ConflictIDs {
		if c := s.conflictByID(cid); c != nil {
			resolutions = append(resolutions, c)
		}
	}
	doc := deliveredChart{
		SchemaVersion:   SchemaVersion,
		CandidateID:     cand.ID,
		QueryID:         cand.QueryID,
		SnapshotID:      snap.ID,
		SnapshotVersion: snap.Version,
		Version:         cand.Version,
		Chart:           cand.Config,
		LockedQuery:     snap.Query,
		Resolutions:     resolutions,
		DeliveredAt:     now.UTC(),
		Caller:          caller,
	}
	name := fmt.Sprintf("%s-v%d.json", cand.ID, cand.Version)
	path := filepath.Join(s.dropDir, name)
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return nil, err
	}

	delivery := &Delivery{
		Path:        path,
		Caller:      caller,
		Version:     cand.Version,
		SnapshotID:  snap.ID,
		DeliveredAt: now.UTC(),
	}
	cand.Status = CandidateDelivered
	cand.Delivery = delivery
	cand.UpdatedAt = now.UTC()
	if err := s.persist(); err != nil {
		return nil, err
	}
	return delivery, nil
}
