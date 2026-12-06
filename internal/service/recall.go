package service

import (
	"fmt"
	"time"

	"handoff-gateway/internal/domain"
)

// RecallRequest is a memory retrieval attempt. Grant and lease IDs are the
// capability anchors; actor ID must match the grant holder.
type RecallRequest struct {
	Actor     domain.Actor `json:"actor"`
	MemoryID  string       `json:"memoryId"`
	GrantID   string       `json:"grantId"`
	LeaseID   string       `json:"leaseId,omitempty"`
	HandoffID string       `json:"handoffId,omitempty"`
	RunNumber int64        `json:"runNumber,omitempty"`
	Query     string       `json:"query,omitempty"`
}

// RecallResult contains the authorized memory plus all verification anchors.
type RecallResult struct {
	Memory      domain.Memory `json:"memory"`
	Grant       domain.Grant  `json:"grant"`
	Lease       domain.Lease  `json:"lease"`
	Run         domain.Run    `json:"run"`
	SnapshotID  string        `json:"snapshotId,omitempty"`
	RetrievedAt time.Time     `json:"retrievedAt"`
}

// Recall enforces grant ownership/status, lease deadline, pinned memory
// version, handoff state, run number, and snapshot-chain integrity.
func (s *Service) Recall(req RecallRequest) (*RecallResult, error) {
	if err := requireActor(req.Actor); err != nil {
		return nil, err
	}
	if req.MemoryID == "" || req.GrantID == "" {
		return nil, validationError("memoryId and grantId are required")
	}
	if err := s.refreshExpirations(); err != nil {
		return nil, err
	}

	var result RecallResult
	err := s.store.Update(func(d *domain.Data) error {
		now := s.Now()
		grant := findGrant(d, req.GrantID)
		if grant == nil {
			return permissionError("grant %q was not found", req.GrantID)
		}
		if grant.AgentID != req.Actor.ID {
			return permissionError("actor %q does not own grant %q", req.Actor.ID, grant.ID)
		}
		if grant.Status == domain.GrantExpired || grant.Status == domain.GrantRevoked || grant.Status == domain.GrantDenied {
			return fmt.Errorf("%w: grant %s is %s (%s)", domain.ErrExpired, grant.ID, grant.Status, grant.RevokeReason)
		}
		if grant.Status != domain.GrantActive {
			return permissionError("grant %s is %s and is not active", grant.ID, grant.Status)
		}

		lease := findLease(d, grant.LeaseID)
		if lease == nil {
			return permissionError("grant %s has no lease", grant.ID)
		}
		if req.LeaseID != "" && req.LeaseID != lease.ID {
			return permissionError("lease %q does not match grant lease %q", req.LeaseID, lease.ID)
		}
		if !lease.ActiveAt(now) {
			return fmt.Errorf("%w: lease %s status=%s expires=%s", domain.ErrExpired, lease.ID, lease.Status, lease.ExpiresAt)
		}

		memory := findMemory(d, req.MemoryID)
		if memory == nil {
			return notFound("memory", req.MemoryID)
		}
		if grant.MemoryID != req.MemoryID {
			return permissionError("grant %s is scoped to memory %s, not %s", grant.ID, grant.MemoryID, req.MemoryID)
		}
		if grant.MemoryVersion != memory.Version {
			return conflictError("memory %s version %d does not match granted version %d",
				memory.ID, memory.Version, grant.MemoryVersion)
		}
		if !memory.AvailableAt(now) {
			return fmt.Errorf("%w: memory %s is unavailable", domain.ErrExpired, memory.ID)
		}
		if !grant.ExpiresAt.IsZero() && !now.Before(grant.ExpiresAt) {
			return fmt.Errorf("%w: grant %s deadline %s reached", domain.ErrExpired, grant.ID, grant.ExpiresAt)
		}

		handoffID := grant.HandoffID
		var handoff *domain.Handoff
		if handoffID != "" {
			handoff = findHandoff(d, handoffID)
			if handoff == nil {
				return snapshotError("grant %s references missing handoff", grant.ID)
			}
			if handoff.Status != domain.HandoffSucceeded {
				return permissionError("handoff %s status is %s", handoff.ID, handoff.Status)
			}
			if handoff.RunNumber != grant.RunNumber {
				return snapshotError("grant %s run number %d differs from handoff %s run %d",
					grant.ID, grant.RunNumber, handoff.ID, handoff.RunNumber)
			}
			if req.HandoffID != "" && req.HandoffID != handoff.ID {
				return permissionError("request handoff %q does not match grant handoff %q", req.HandoffID, handoff.ID)
			}
		} else if req.HandoffID != "" {
			return permissionError("legacy grant %s is not bound to handoff %q", grant.ID, req.HandoffID)
		}
		if req.RunNumber != 0 && req.RunNumber != grant.RunNumber {
			return snapshotError("request run number %d does not match authorized run %d",
				req.RunNumber, grant.RunNumber)
		}
		run := findRun(d, grant.RunID)
		if run == nil || run.Number != grant.RunNumber {
			return snapshotError("grant %s references invalid run anchor", grant.ID)
		}
		report := verifyIntegrity(d, now)
		if !report.OK {
			return snapshotError("snapshot/run verification failed: %s", joinMismatches(report.Mismatches))
		}

		snapshotID := ""
		for i := range d.Snapshots {
			snap := &d.Snapshots[i]
			if handoff != nil && snap.HandoffID == handoff.ID && snap.Kind == "handoff_succeeded" {
				snapshotID = snap.ID
			}
		}
		appendEvent(d, now, req.Actor, "memory.recall", grant.RunNumber, handoffID, memory.ID,
			"allow", "authorized memory recall", map[string]any{
				"grant_id": grant.ID, "lease_id": lease.ID, "snapshot_id": snapshotID,
				"run_number": grant.RunNumber,
			})
		result = RecallResult{
			Memory:      *memory,
			Grant:       *grant,
			Lease:       *lease,
			Run:         *run,
			SnapshotID:  snapshotID,
			RetrievedAt: now,
		}
		return nil
	})
	if err != nil {
		s.recordRecallDenial(req, err)
		return nil, err
	}
	return &result, nil
}

func joinMismatches(mismatches []string) string {
	if len(mismatches) == 0 {
		return "unknown"
	}
	out := ""
	for i, item := range mismatches {
		if i > 0 {
			out += "; "
		}
		out += item
	}
	return out
}

func (s *Service) recordRecallDenial(req RecallRequest, cause error) {
	_ = s.store.Update(func(d *domain.Data) error {
		now := s.Now()
		runNumber := req.RunNumber
		handoffID := req.HandoffID
		if grant := findGrant(d, req.GrantID); grant != nil {
			runNumber = grant.RunNumber
			handoffID = grant.HandoffID
		}
		reason := "access denied"
		if cause != nil {
			reason = cause.Error()
		}
		appendEvent(d, now, req.Actor, "memory.recall", runNumber, handoffID, req.MemoryID,
			"deny", reason, map[string]any{"grant_id": req.GrantID})
		return nil
	})
}
