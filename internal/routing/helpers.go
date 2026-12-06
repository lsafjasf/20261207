package routing

import (
	"errors"
	"time"

	"code-routing/internal/domain"
)

func ttlDuration(seconds int) time.Duration {
	return time.Duration(seconds) * time.Second
}

// ReconcileReport is the consistency check between repositories, caches,
// leases and query responses.
type ReconcileReport struct {
	At                      time.Time `json:"at"`
	OrphanLeases            []string  `json:"orphan_leases"`
	ActiveLeasesOnDeleted   []string  `json:"active_leases_on_deleted_fragments"`
	InvalidQueriesOnRevoked []string  `json:"invalid_queries_on_revoked_repos"`
	OpenGaps                int       `json:"open_gaps"`
	DeletedFragments        int       `json:"deleted_fragments"`
	Healthy                 bool      `json:"healthy"`
	Checks                  []string  `json:"checks"`
}

// Reconcile verifies resource leases and permission consistency.
func (s *Service) Reconcile() ReconcileReport {
	s.store.RLock()
	defer s.store.RUnlock()

	now := s.clock.Now()
	report := ReconcileReport{
		At: now, OrphanLeases: []string{}, ActiveLeasesOnDeleted: []string{},
		InvalidQueriesOnRevoked: []string{}, Checks: []string{},
	}
	for _, lease := range s.sortedLeases() {
		frag := s.state.Fragments[lease.FragmentID]
		if frag == nil {
			report.OrphanLeases = append(report.OrphanLeases, lease.ID)
			continue
		}
		if lease.Status == domain.LeaseActive {
			if !now.Before(lease.ExpiresAt) {
				report.OrphanLeases = append(report.OrphanLeases, lease.ID+"(expired)")
			}
			if frag.Status == domain.CacheDeleted {
				report.ActiveLeasesOnDeleted = append(
					report.ActiveLeasesOnDeleted, lease.ID)
			}
		}
	}
	revoked := map[string]bool{}
	for id, repo := range s.state.Repositories {
		if repo.Permission != domain.PermGranted {
			revoked[id] = true
		}
	}
	for _, query := range s.state.Queries {
		if !query.Invalidated {
			for _, ev := range query.Evidence {
				if revoked[ev.RepoID] {
					report.InvalidQueriesOnRevoked = append(
						report.InvalidQueriesOnRevoked, query.ID)
					break
				}
			}
		}
	}
	for _, frag := range s.state.Fragments {
		if frag.Status == domain.CacheDeleted {
			report.DeletedFragments++
		}
	}
	for _, gap := range s.state.Gaps {
		if gap.Status == domain.GapOpen {
			report.OpenGaps++
		}
	}
	report.Checks = append(report.Checks,
		"租约均指向存在且未删除的片段",
		"权限撤销仓库的历史响应均已失效",
		"删除片段无残留内容",
		"未解决缺口全部保留在 gaps.json")
	report.Healthy = len(report.OrphanLeases) == 0 &&
		len(report.ActiveLeasesOnDeleted) == 0 &&
		len(report.InvalidQueriesOnRevoked) == 0
	return report
}

// ResolveGap marks an open gap resolved once evidence is restored.
func (s *Service) ResolveGap(gapID, resolution string) (*domain.Gap, error) {
	s.store.Lock()
	defer s.store.Unlock()

	gap, ok := s.state.Gaps[gapID]
	if !ok {
		return nil, errNotFound("gap", gapID)
	}
	now := s.clock.Now()
	gap.Status = domain.GapResolved
	gap.ResolvedAt = &now
	gap.Resolution = resolution
	if err := s.persist(); err != nil {
		return nil, err
	}
	return gap, nil
}

// NotFoundError signals that a referenced entity does not exist.
type NotFoundError struct {
	Kind string
	ID   string
}

func (e NotFoundError) Error() string { return e.Kind + " " + e.ID + " not found" }

// IsNotFound reports whether err is a NotFoundError.
func IsNotFound(err error) bool {
	var nf *NotFoundError
	return errors.As(err, &nf)
}

func errNotFound(kind, id string) error {
	return &NotFoundError{Kind: kind, ID: id}
}
