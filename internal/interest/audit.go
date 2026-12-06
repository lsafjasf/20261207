package interest

import "sort"

// ReconciliationReport is the post-revocation invariant check. It lets an
// operator verify resource leases and history snapshots in one call.
type ReconciliationReport struct {
	CheckedAt        string         `json:"checkedAt"`
	CacheVersion     int            `json:"cacheVersion"`
	RevokedItems     []string       `json:"revokedItems"`
	LeakActiveLeases []Lease        `json:"leakActiveLeases"`
	ReleasedByRevoke int            `json:"releasedByRevoke"`
	SnapshotCoverage map[string]int `json:"snapshotCoverage"`
	Healthy          bool           `json:"healthy"`
	Violations       []string       `json:"violations,omitempty"`
}

// Reconcile walks the journal and asserts the two core guarantees:
//
//  1. no active lease may reference a revoked item (cache was dropped);
//  2. every item that changed phase has at least one authorization
//     snapshot retaining its old value.
func (s *Service) Reconcile() ReconciliationReport {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.clock.Now()
	report := ReconciliationReport{
		CheckedAt:        now.UTC().Format("2006-01-02T15:04:05Z07:00"),
		CacheVersion:     s.journal.CacheVersion,
		SnapshotCoverage: map[string]int{},
	}

	revoked := map[string]*Item{}
	ids := make([]string, 0, len(s.journal.Items))
	for id, it := range s.journal.Items {
		ids = append(ids, id)
		if it.Phase == PhaseRevoked {
			revoked[id] = it
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		if it := s.journal.Items[id]; it.Phase == PhaseRevoked {
			report.RevokedItems = append(report.RevokedItems, it.Tag)
		}
	}

	for _, snap := range s.journal.Snapshots {
		report.SnapshotCoverage[snap.ItemID]++
		if snap.Action == "revoke" {
			report.ReleasedByRevoke++
		}
	}

	for _, lease := range s.journal.Leases {
		active := !lease.Released && lease.ExpiresAt.After(now)
		if active {
			if _, bad := revoked[lease.ItemID]; bad {
				report.LeakActiveLeases = append(report.LeakActiveLeases, *lease)
			}
		}
	}

	for _, id := range ids {
		it := s.journal.Items[id]
		if it.Phase == PhaseInferred {
			continue
		}
		if report.SnapshotCoverage[id] == 0 {
			report.Violations = append(report.Violations,
				"item "+id+" is "+string(it.Phase)+" without authorization snapshot")
		}
	}
	if len(report.LeakActiveLeases) > 0 {
		report.Violations = append(report.Violations,
			"active leases still reference revoked items")
	}
	report.Healthy = len(report.Violations) == 0
	return report
}

// ItemHistory returns every snapshot touching one item, oldest first.
func (s *Service) ItemHistory(userID, itemID string) ([]AuthorizationSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.ownedItemLocked(itemID, userID); err != nil {
		return nil, err
	}
	out := make([]AuthorizationSnapshot, 0)
	for _, snap := range s.journal.Snapshots {
		if snap.ItemID == itemID {
			out = append(out, snap)
		}
	}
	return out, nil
}

// JournalPath exposes where snapshots and usage records are persisted.
func (s *Service) JournalPath() string { return s.store.Path() }
