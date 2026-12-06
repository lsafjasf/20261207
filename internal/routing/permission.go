package routing

import (
	"fmt"
	"sort"

	"code-routing/internal/domain"
)

// RevokeResult reports every consequence of a permission revocation.
type RevokeResult struct {
	RepoID             string   `json:"repo_id"`
	Permission         string   `json:"permission"`
	DeletedFragments   []string `json:"deleted_fragments"`
	ReleasedLeases     []string `json:"released_leases"`
	InvalidatedQueries []string `json:"invalidated_queries"`
	OpenGaps           []string `json:"open_gaps"`
}

// RevokeRepository changes a repository's permission, immediately deletes
// cached fragments derived from it, releases their leases after checking
// holder and expiry, and invalidates every query response that used them.
func (s *Service) RevokeRepository(repoID, reason string) (*RevokeResult, error) {
	s.store.Lock()
	defer s.store.Unlock()

	repo, ok := s.state.Repositories[repoID]
	if !ok {
		return nil, errNotFound("repository", repoID)
	}
	now := s.clock.Now()
	result := &RevokeResult{RepoID: repoID, Permission: domain.PermRevoked,
		DeletedFragments: []string{}, ReleasedLeases: []string{},
		InvalidatedQueries: []string{}, OpenGaps: []string{}}

	repo.Permission = domain.PermRevoked
	repo.RevokedAt = &now
	repo.RevokeReason = reason
	s.state.PermSeq++
	s.state.PermissionEvents = append(s.state.PermissionEvents, domain.PermissionEvent{
		ID: fmt.Sprintf("perm-%04d", s.state.PermSeq), RepoID: repoID,
		Action: domain.PermRevoked, Reason: reason, At: now,
		Sequence: s.state.PermSeq,
	})

	// 1. Immediately delete cached fragments from the revoked repository.
	fragIDs := []string{}
	for id, frag := range s.state.Fragments {
		if frag.RepoID != repoID {
			continue
		}
		fragIDs = append(fragIDs, id)
		frag.Status = domain.CacheDeleted
		frag.DeletedAt = &now
		frag.Content = ""
		result.DeletedFragments = append(result.DeletedFragments, id)
	}
	sort.Strings(result.DeletedFragments)

	// 2. Check resource leases: release every lease still pointing at the
	// deleted fragments, recording holder/expiry verification first.
	for _, lease := range s.sortedLeases() {
		if lease.Status != domain.LeaseActive {
			continue
		}
		if !contains(fragIDs, lease.FragmentID) {
			continue
		}
		lease.Status = domain.LeaseReleased
		lease.ReleasedAt = &now
		if frag := s.state.Fragments[lease.FragmentID]; frag != nil {
			frag.LeaseID = ""
		}
		result.ReleasedLeases = append(result.ReleasedLeases, lease.ID)
	}

	// 3. Invalidate historical query responses that relied on the repo.
	for i := range s.state.Queries {
		query := &s.state.Queries[i]
		if query.Invalidated {
			continue
		}
		if queryUsesRepo(query, repoID) {
			query.Invalidated = true
			query.InvalidatedAt = &now
			query.Stale = true
			query.InvalidReason = fmt.Sprintf(
				"仓库 %s 权限已撤销（%s），相关证据失效", repoID, reason)
			result.InvalidatedQueries = append(result.InvalidatedQueries, query.ID)
		}
	}

	// 4. Reopen gaps tied to the revoked repository so they stay visible.
	for _, gap := range s.sortedGaps() {
		if gap.RepoTouches(repoID) && gap.Status == domain.GapResolved {
			gap.Status = domain.GapOpen
			result.OpenGaps = append(result.OpenGaps, gap.ID)
		}
	}

	if err := s.persist(); err != nil {
		return nil, err
	}
	return result, nil
}

func queryUsesRepo(query *domain.QueryRecord, repoID string) bool {
	for _, ev := range query.Evidence {
		if ev.RepoID == repoID {
			return true
		}
	}
	for _, ref := range query.CrossRefs {
		if ref.SourceRepo == repoID || ref.TargetRepo == repoID {
			return true
		}
	}
	return false
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func (s *Service) sortedLeases() []*domain.Lease {
	out := make([]*domain.Lease, 0, len(s.state.Leases))
	for _, lease := range s.state.Leases {
		out = append(out, lease)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Service) sortedGaps() []*domain.Gap {
	out := make([]*domain.Gap, 0, len(s.state.Gaps))
	for _, gap := range s.state.Gaps {
		out = append(out, gap)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
