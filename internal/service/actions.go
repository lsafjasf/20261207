package service

import (
	"sort"
	"time"

	"prefexplain/internal/domain"
	"prefexplain/internal/ranker"
	"prefexplain/internal/snapshot"
)

const (
	eventDisabled = "preference_disabled"
	eventDeleted  = "preference_deleted"
)

func (s *Service) appendRevisionLocked(tenantID, action, preferenceID string) domain.Revision {
	revision := domain.Revision{
		Revision:     len(s.trail[tenantID]) + 1,
		At:           s.now(),
		Action:       action,
		PreferenceID: preferenceID,
		Versions:     s.versionsLocked(tenantID),
	}
	s.trail[tenantID] = append(s.trail[tenantID], revision)
	return revision
}

func (s *Service) buildEnvelopeLocked(tenantID, event, action, preferenceID string,
	prefVersion, revision int, result *domain.Result, diff []domain.DiffEntry,
	invalidated []domain.Reason) domain.SnapshotEnvelope {
	now := s.now()
	return domain.SnapshotEnvelope{
		Schema:             snapshot.SchemaV1,
		SnapshotID:         "snap-" + now.UTC().Format("20060102t150405z") + "-" + randomHex(3),
		TenantID:           tenantID,
		CreatedAt:          now,
		ScenarioRunID:      result.RunID,
		Event:              event,
		Action:             action,
		PreferenceID:       preferenceID,
		PreferenceVersion:  prefVersion,
		MemoryRevision:     revision,
		MemoryVersions:     s.versionsLocked(tenantID),
		Result:             result,
		Diff:               diff,
		InvalidatedReasons: invalidated,
	}
}

func (s *Service) writeSnapshotLocked(env domain.SnapshotEnvelope, slug, preferenceID string) (string, string, string, error) {
	return snapshot.Write(s.root, env.TenantID, slug, preferenceID, s.now(), env)
}

// Disable turns a preference off without deleting it: its factors leave the
// ranking and the snapshot records the post-disable result. The preference
// version and the tenant memory revision both advance.
func (s *Service) Disable(tenantID, preferenceID, _ string) (*domain.ActionReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	pref, err := s.prefLocked(tenantID, preferenceID)
	if err != nil {
		return nil, err
	}
	if pref.Status == domain.StatusDeleted {
		return nil, domain.NewAPIError(409, "preference_deleted",
			"deleted preference "+preferenceID+" cannot be disabled")
	}
	if pref.Status == domain.StatusDisabled {
		return nil, domain.NewAPIError(409, "preference_already_disabled",
			"preference "+preferenceID+" is already disabled")
	}

	before := s.rankLocked(tenantID)
	pref.Status = domain.StatusDisabled
	pref.Version++
	revision := s.appendRevisionLocked(tenantID, eventDisabled, preferenceID)
	after := s.rankLocked(tenantID)
	diff := ranker.Diff(before, after, []string{preferenceID})
	changed := ranker.ChangedOnly(diff)

	env := s.buildEnvelopeLocked(tenantID, eventDisabled, "disable", preferenceID,
		pref.Version, revision.Revision, after, diff, nil)
	_, relPath, hash6, err := s.writeSnapshotLocked(env, "disabled", preferenceID)
	if err != nil {
		return nil, err
	}

	return &domain.ActionReport{
		TenantID:          tenantID,
		Action:            "disable",
		PreferenceID:      preferenceID,
		PreferenceVersion: pref.Version,
		MemoryRevision:    revision.Revision,
		SnapshotPath:      relPath,
		SnapshotHash:      hash6,
		Before:            before,
		After:             after,
		Diff:              diff,
		ChangedCount:      len(changed),
		RevisionTrail:     append([]domain.Revision(nil), s.trail[tenantID]...),
	}, nil
}

// Enable restores a disabled preference (version advances) and appends a
// revision entry.
func (s *Service) Enable(tenantID, preferenceID string) (*domain.ActionReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	pref, err := s.prefLocked(tenantID, preferenceID)
	if err != nil {
		return nil, err
	}
	if pref.Status != domain.StatusDisabled {
		return nil, domain.NewAPIError(409, "preference_not_disabled",
			"preference "+preferenceID+" is not disabled")
	}
	before := s.rankLocked(tenantID)
	pref.Status = domain.StatusActive
	pref.Version++
	revision := s.appendRevisionLocked(tenantID, "preference_enabled", preferenceID)
	after := s.rankLocked(tenantID)
	diff := ranker.Diff(before, after, []string{preferenceID})
	return &domain.ActionReport{
		TenantID:          tenantID,
		Action:            "enable",
		PreferenceID:      preferenceID,
		PreferenceVersion: pref.Version,
		MemoryRevision:    revision.Revision,
		Before:            before,
		After:             after,
		Diff:              diff,
		ChangedCount:      len(ranker.ChangedOnly(diff)),
		RevisionTrail:     append([]domain.Revision(nil), s.trail[tenantID]...),
	}, nil
}

// Delete permanently removes a preference and synchronously invalidates every
// reason linked to it. Related explanation items disappear from subsequent
// results and the delete snapshot.
func (s *Service) Delete(tenantID, preferenceID string) (*domain.ActionReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	pref, err := s.prefLocked(tenantID, preferenceID)
	if err != nil {
		return nil, err
	}
	if pref.Status == domain.StatusDeleted {
		return nil, domain.NewAPIError(409, "preference_already_deleted",
			"preference "+preferenceID+" is already deleted")
	}

	before := s.rankLocked(tenantID)
	pref.Status = domain.StatusDeleted
	pref.Version++

	invalidated := s.invalidateReasonsLocked(tenantID, preferenceID)
	sortReasonsByInitialRank(invalidated, s.initial[tenantID])

	revision := s.appendRevisionLocked(tenantID, eventDeleted, preferenceID)
	after := s.rankLocked(tenantID)
	diff := ranker.Diff(before, after, []string{preferenceID})

	env := s.buildEnvelopeLocked(tenantID, eventDeleted, "delete", preferenceID,
		pref.Version, revision.Revision, after, diff, invalidated)
	_, relPath, hash6, err := s.writeSnapshotLocked(env, "deleted", preferenceID)
	if err != nil {
		return nil, err
	}

	return &domain.ActionReport{
		TenantID:           tenantID,
		Action:             "delete",
		PreferenceID:       preferenceID,
		PreferenceVersion:  pref.Version,
		MemoryRevision:     revision.Revision,
		SnapshotPath:       relPath,
		SnapshotHash:       hash6,
		Before:             before,
		After:              after,
		Diff:               diff,
		ChangedCount:       len(ranker.ChangedOnly(diff)),
		InvalidatedReasons: invalidated,
		RevisionTrail:      append([]domain.Revision(nil), s.trail[tenantID]...),
	}, nil
}

func (s *Service) invalidateReasonsLocked(tenantID, preferenceID string) []domain.Reason {
	now := s.now()
	var invalidated []domain.Reason
	for id, reason := range s.reasons {
		if reason.TenantID != tenantID || reason.PreferenceID != preferenceID {
			continue
		}
		if reason.Status != domain.ReasonActive {
			continue
		}
		updated := *reason
		updated.Status = domain.ReasonInvalidated
		at := now
		updated.InvalidatedAt = &at
		updated.InvalidateReason = "preference_deleted"
		s.reasons[id] = &updated
		invalidated = append(invalidated, updated)
	}
	return invalidated
}

// sortReasonsByInitialRank orders invalidated reasons by the candidate's rank
// in the seeded v1 result (lakeside before yoga in the scenario transcript).
func sortReasonsByInitialRank(reasons []domain.Reason, initial *domain.Result) {
	rankOf := make(map[string]int)
	if initial != nil {
		for _, item := range initial.Items {
			rankOf[item.Candidate.ID] = item.Rank
		}
	}
	sort.SliceStable(reasons, func(i, j int) bool {
		ri, oki := rankOf[reasons[i].CandidateID]
		rj, okj := rankOf[reasons[j].CandidateID]
		if oki && okj && ri != rj {
			return ri < rj
		}
		return reasons[i].ID < reasons[j].ID
	})
}

// SnapshotRoot returns the configured root directory.
func (s *Service) SnapshotRoot() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.root
}

// FormatTimestamp is a small helper for RFC3339Nano rendering.
func FormatTimestamp(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}
