package service

import (
	"fmt"
	"time"

	"handoff-gateway/internal/domain"
)

// Reconcile refreshes deadlines and verifies run numbers, references, and the
// hash-chained historical snapshots.
func (s *Service) Reconcile() (*domain.ReconcileReport, error) {
	if err := s.refreshExpirations(); err != nil {
		return nil, err
	}
	var report domain.ReconcileReport
	err := s.store.View(func(d *domain.Data) error {
		report = verifyIntegrity(d, s.Now())
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &report, nil
}

func verifyIntegrity(d *domain.Data, now time.Time) domain.ReconcileReport {
	r := domain.ReconcileReport{
		CheckedAt:            now,
		Mismatches:           []string{},
		RunNumbersOK:         true,
		SnapshotChainOK:      true,
		ReferencesOK:         true,
		TerminalRevocationOK: true,
	}
	r.RunCount = len(d.Runs)
	r.SnapshotCount = len(d.Snapshots)
	r.GrantCount = len(d.Grants)
	r.LeaseCount = len(d.Leases)
	for _, g := range d.Grants {
		switch g.Status {
		case domain.GrantActive:
			r.ActiveGrantCount++
		}
	}
	for _, l := range d.Leases {
		switch l.Status {
		case domain.LeaseActive:
			r.ActiveLeaseCount++
		case domain.LeaseExpired:
			r.ExpiredLeaseCount++
		}
	}

	runByID := make(map[string]domain.Run, len(d.Runs))
	runNumbers := make(map[int64]string, len(d.Runs))
	for _, run := range d.Runs {
		runByID[run.ID] = run
		if run.Number <= 0 {
			addMismatch(&r, "run %s has non-positive number %d", run.ID, run.Number)
			r.RunNumbersOK = false
		}
		if previous, exists := runNumbers[run.Number]; exists {
			addMismatch(&r, "duplicate run number %d: %s and %s", run.Number, previous, run.ID)
			r.RunNumbersOK = false
		}
		runNumbers[run.Number] = run.ID
	}
	if d.Meta.RunSequence != int64(len(d.Runs)) {
		addMismatch(&r, "run sequence %d does not match run count %d", d.Meta.RunSequence, len(d.Runs))
		r.RunNumbersOK = false
	}
	for number := int64(1); number <= int64(len(d.Runs)); number++ {
		if _, ok := runNumbers[number]; !ok {
			addMismatch(&r, "missing monotonic run number R-%04d", number)
			r.RunNumbersOK = false
		}
	}

	for _, h := range d.Handoffs {
		run, ok := runByID[h.RunID]
		if !ok {
			addMismatch(&r, "handoff %s references missing run %s", h.ID, h.RunID)
			r.ReferencesOK = false
		} else if run.Number != h.RunNumber {
			addMismatch(&r, "handoff %s run number %d does not match run %s number %d",
				h.ID, h.RunNumber, run.ID, run.Number)
			r.ReferencesOK = false
		}
		for _, item := range h.Checklist {
			if item.GrantID == "" {
				continue
			}
			grant := findGrant(d, item.GrantID)
			if grant == nil {
				addMismatch(&r, "item %s references missing grant %s", item.ID, item.GrantID)
				r.ReferencesOK = false
				continue
			}
			if grant.HandoffID != h.ID || grant.RunNumber != h.RunNumber ||
				grant.MemoryID != item.MemoryID || grant.MemoryVersion != item.MemoryVersion {
				addMismatch(&r, "grant %s does not match checklist item %s", grant.ID, item.ID)
				r.ReferencesOK = false
			}
		}
		if h.LeaseID != "" {
			lease := findLease(d, h.LeaseID)
			if lease == nil {
				addMismatch(&r, "handoff %s references missing lease %s", h.ID, h.LeaseID)
				r.ReferencesOK = false
			} else if lease.RunNumber != h.RunNumber || (lease.HandoffID != "" && lease.HandoffID != h.ID) {
				addMismatch(&r, "lease %s does not match handoff %s run number", lease.ID, h.ID)
				r.ReferencesOK = false
			}
		}
		if isTerminalStatus(h.Status) {
			for _, g := range d.Grants {
				if g.HandoffID == h.ID && (g.Status == domain.GrantActive ||
					g.Status == domain.GrantConfirmed || g.Status == domain.GrantProposed) {
					addMismatch(&r, "terminal handoff %s still has non-revoked grant %s (%s)",
						h.ID, g.ID, g.Status)
					r.TerminalRevocationOK = false
				}
			}
			for _, l := range d.Leases {
				if l.HandoffID == h.ID && (l.Status == domain.LeaseActive || l.Status == domain.LeasePending) {
					addMismatch(&r, "terminal handoff %s still has open lease %s", h.ID, l.ID)
					r.TerminalRevocationOK = false
				}
			}
		}
	}

	for _, g := range d.Grants {
		if _, ok := runByID[g.RunID]; !ok {
			addMismatch(&r, "grant %s references missing run %s", g.ID, g.RunID)
			r.ReferencesOK = false
		}
		if findMemory(d, g.MemoryID) == nil {
			addMismatch(&r, "grant %s references missing memory %s", g.ID, g.MemoryID)
			r.ReferencesOK = false
		}
		if g.LeaseID != "" {
			lease := findLease(d, g.LeaseID)
			if lease == nil {
				addMismatch(&r, "grant %s references missing lease %s", g.ID, g.LeaseID)
				r.ReferencesOK = false
			} else if lease.AgentID != g.AgentID {
				addMismatch(&r, "grant %s agent does not match lease %s holder", g.ID, lease.ID)
				r.ReferencesOK = false
			}
		}
	}
	for _, l := range d.Leases {
		if _, ok := runByID[l.RunID]; !ok {
			addMismatch(&r, "lease %s references missing run %s", l.ID, l.RunID)
			r.ReferencesOK = false
		}
		if l.HandoffID != "" && findHandoff(d, l.HandoffID) == nil {
			addMismatch(&r, "lease %s references missing handoff %s", l.ID, l.HandoffID)
			r.ReferencesOK = false
		}
	}

	previousHash := ""
	expectedSequence := int64(1)
	for _, snap := range d.Snapshots {
		if snap.Sequence != expectedSequence {
			addMismatch(&r, "snapshot %s sequence %d expected %d", snap.ID, snap.Sequence, expectedSequence)
			r.SnapshotChainOK = false
		}
		if snap.PreviousHash != previousHash {
			addMismatch(&r, "snapshot %s breaks previous-hash chain", snap.ID)
			r.SnapshotChainOK = false
		}
		if snapshotHash(snap) != snap.Hash {
			addMismatch(&r, "snapshot %s checksum mismatch", snap.ID)
			r.SnapshotChainOK = false
		}
		if snap.RunID != "" {
			run, ok := runByID[snap.RunID]
			if !ok || run.Number != snap.RunNumber {
				addMismatch(&r, "snapshot %s has invalid run number %d", snap.ID, snap.RunNumber)
				r.SnapshotChainOK = false
			}
		}
		if snap.HandoffID != "" {
			h := findHandoff(d, snap.HandoffID)
			if h == nil || h.RunNumber != snap.RunNumber {
				addMismatch(&r, "snapshot %s has invalid handoff/run anchor", snap.ID)
				r.SnapshotChainOK = false
			}
		}
		previousHash = snap.Hash
		expectedSequence++
	}
	if d.Meta.SnapshotSequence != int64(len(d.Snapshots)) {
		addMismatch(&r, "snapshot sequence %d does not match snapshot count %d",
			d.Meta.SnapshotSequence, len(d.Snapshots))
		r.SnapshotChainOK = false
	}

	r.OK = r.RunNumbersOK && r.SnapshotChainOK && r.ReferencesOK && r.TerminalRevocationOK && len(r.Mismatches) == 0
	return r
}

func addMismatch(r *domain.ReconcileReport, format string, args ...any) {
	r.Mismatches = append(r.Mismatches, fmt.Sprintf(format, args...))
}
