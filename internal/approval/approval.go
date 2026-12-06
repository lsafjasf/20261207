// Package approval manages exception requests. Every revision keeps the
// previous values in an append-only history and takes a JSON snapshot.
package approval

import (
	"fmt"
	"time"

	"sdkdep/internal/model"
	"sdkdep/internal/store"
)

type Service struct {
	State *store.StateStore
}

func approvalID(projectID, symbol string) string {
	return fmt.Sprintf("ap-%s-%s", projectID, sanitize(symbol))
}

// Request opens a new exception request or returns the existing one.
func (s *Service) Request(projectID, symbol, reason string, expiresAt time.Time) (model.Approval, string, error) {
	approvals, err := s.State.LoadApprovals()
	if err != nil {
		return model.Approval{}, "", err
	}
	id := approvalID(projectID, symbol)
	for _, existing := range approvals {
		if existing.ID == id {
			return existing, "", nil
		}
	}

	incoming := model.Approval{
		ID:        id,
		ProjectID: projectID,
		Symbol:    symbol,
		Reason:    reason,
		Status:    "requested",
		ExpiresAt: expiresAt,
		UpdatedAt: s.State.Now(),
	}
	return s.State.UpsertApproval(incoming)
}

// Decide applies an approve/revoke decision. The old reason, status and expiry
// are appended to History before the new values are written.
func (s *Service) Decide(projectID, symbol, status, reason string, expiresAt time.Time) (model.Approval, string, error) {
	approvals, err := s.State.LoadApprovals()
	if err != nil {
		return model.Approval{}, "", err
	}

	id := approvalID(projectID, symbol)
	var current *model.Approval
	for i := range approvals {
		if approvals[i].ID == id {
			current = &approvals[i]
			break
		}
	}
	if current == nil {
		return model.Approval{}, "", fmt.Errorf("approval %s not found", id)
	}

	incoming := model.Approval{
		ID:        current.ID,
		ProjectID: current.ProjectID,
		Symbol:    current.Symbol,
		Reason:    reason,
		Status:    status,
		ExpiresAt: expiresAt,
		History:   append([]model.ApprovalRevision{}, current.History...),
		UpdatedAt: s.State.Now(),
	}
	return s.State.UpsertApproval(incoming)
}

// ActiveByProject returns current, non-expired approved exceptions grouped by
// project ID.
func ActiveByProject(approvals []model.Approval, now time.Time) map[string][]model.Approval {
	active := map[string][]model.Approval{}
	for _, approval := range approvals {
		if approval.Status != "approved" || !approval.ExpiresAt.After(now) {
			continue
		}
		active[approval.ProjectID] = append(active[approval.ProjectID], approval)
	}
	return active
}

func sanitize(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
			out = append(out, c)
		default:
			out = append(out, '-')
		}
	}
	return string(out)
}
