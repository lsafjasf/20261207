// Package service implements the cross-agent handoff workflow, trimmed
// checklist confirmation, authorization/lease enforcement, and reconciliation.
package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"handoff-gateway/internal/domain"
	"handoff-gateway/internal/store"
)

// DefaultLeaseTTL is used when a handoff request does not specify a duration.
const DefaultLeaseTTL = 30 * time.Minute

// Service coordinates the JSON store and handoff invariants.
type Service struct {
	store *store.Store
}

// New creates a service backed by st.
func New(st *store.Store) *Service { return &Service{store: st} }

// Store exposes the repository for tests and operational tooling.
func (s *Service) Store() *store.Store { return s.store }

// DataDir returns the JSON data directory.
func (s *Service) DataDir() string { return s.store.Dir() }

// Now returns the store clock, allowing deterministic tests and mock runs.
func (s *Service) Now() time.Time { return s.store.Now() }

func newID(prefix string) string {
	var raw [10]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	}
	return prefix + "_" + hex.EncodeToString(raw[:])
}

func requireActor(actor domain.Actor) error {
	if actor.ID == "" {
		return fmt.Errorf("%w: missing actor id", domain.ErrInvalidArgument)
	}
	return nil
}

func requireRole(actor domain.Actor, roles ...string) error {
	if err := requireActor(actor); err != nil {
		return err
	}
	for _, role := range roles {
		if actor.Role == role {
			return nil
		}
	}
	return fmt.Errorf("%w: actor %q with role %q is not allowed",
		domain.ErrPermission, actor.ID, actor.Role)
}

// ErrorCode maps domain sentinel errors to stable API error codes.
func ErrorCode(err error) string {
	switch {
	case errors.Is(err, domain.ErrPermission):
		return "permission_denied"
	case errors.Is(err, domain.ErrExpired):
		return "expired"
	case errors.Is(err, domain.ErrSnapshot):
		return "snapshot_verification_failed"
	case errors.Is(err, domain.ErrConflict):
		return "conflict"
	case errors.Is(err, domain.ErrNotFound):
		return "not_found"
	case errors.Is(err, domain.ErrInvalidArgument):
		return "invalid_argument"
	default:
		return "internal_error"
	}
}

func minTime(a, b time.Time) time.Time {
	if a.IsZero() {
		return b
	}
	if b.IsZero() {
		return a
	}
	if a.Before(b) {
		return a
	}
	return b
}

func appendEvent(d *domain.Data, now time.Time, actor domain.Actor, eventType string,
	runNumber int64, handoffID, resource, decision, reason string, details map[string]any) {
	d.Meta.EventSequence++
	d.Events = append(d.Events, domain.Event{
		Sequence:  d.Meta.EventSequence,
		ID:        newID("evt"),
		At:        now,
		Type:      eventType,
		Actor:     actor,
		RunNumber: runNumber,
		HandoffID: handoffID,
		Resource:  resource,
		Decision:  decision,
		Reason:    reason,
		Details:   details,
	})
}

func snapshotHash(snap domain.Snapshot) string {
	body := struct {
		Sequence     int64          `json:"sequence"`
		RunID        string         `json:"runId"`
		RunNumber    int64          `json:"runNumber"`
		HandoffID    string         `json:"handoffId"`
		Kind         string         `json:"kind"`
		At           time.Time      `json:"at"`
		PreviousHash string         `json:"previousHash"`
		Summary      map[string]any `json:"summary"`
	}{
		Sequence:     snap.Sequence,
		RunID:        snap.RunID,
		RunNumber:    snap.RunNumber,
		HandoffID:    snap.HandoffID,
		Kind:         snap.Kind,
		At:           snap.At,
		PreviousHash: snap.PreviousHash,
		Summary:      snap.Summary,
	}
	raw, _ := json.Marshal(body)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func appendSnapshot(d *domain.Data, now time.Time, run *domain.Run, handoff *domain.Handoff,
	kind string, summary map[string]any) *domain.Snapshot {
	d.Meta.SnapshotSequence++
	previous := ""
	if len(d.Snapshots) > 0 {
		previous = d.Snapshots[len(d.Snapshots)-1].Hash
	}
	runID, runNumber := "", int64(0)
	if run != nil {
		runID = run.ID
		runNumber = run.Number
	}
	handoffID := ""
	if handoff != nil {
		handoffID = handoff.ID
	}
	snap := domain.Snapshot{
		Sequence:     d.Meta.SnapshotSequence,
		ID:           newID("snap"),
		RunID:        runID,
		RunNumber:    runNumber,
		HandoffID:    handoffID,
		Kind:         kind,
		At:           now,
		PreviousHash: previous,
		Summary:      summary,
	}
	snap.Hash = snapshotHash(snap)
	d.Snapshots = append(d.Snapshots, snap)
	return &snap
}

func findHandoff(d *domain.Data, id string) *domain.Handoff {
	for i := range d.Handoffs {
		if d.Handoffs[i].ID == id {
			return &d.Handoffs[i]
		}
	}
	return nil
}

func findItem(h *domain.Handoff, itemID string) *domain.ChecklistItem {
	for i := range h.Checklist {
		if h.Checklist[i].ID == itemID {
			return &h.Checklist[i]
		}
	}
	return nil
}

func findGrant(d *domain.Data, id string) *domain.Grant {
	for i := range d.Grants {
		if d.Grants[i].ID == id {
			return &d.Grants[i]
		}
	}
	return nil
}

func findLease(d *domain.Data, id string) *domain.Lease {
	for i := range d.Leases {
		if d.Leases[i].ID == id {
			return &d.Leases[i]
		}
	}
	return nil
}

func findMemory(d *domain.Data, id string) *domain.Memory {
	for i := range d.Memories {
		if d.Memories[i].ID == id {
			return &d.Memories[i]
		}
	}
	return nil
}

func findRun(d *domain.Data, id string) *domain.Run {
	for i := range d.Runs {
		if d.Runs[i].ID == id {
			return &d.Runs[i]
		}
	}
	return nil
}
