package service

import (
	"fmt"
	"sort"
	"time"

	"handoff-gateway/internal/domain"
)

// ConfirmationWindow is the informational step-confirmation deadline.
const ConfirmationWindow = 15 * time.Minute

// HandoffRequest is the input for preview and creation.
type HandoffRequest struct {
	Actor           domain.Actor  `json:"actor"`
	TaskID          string        `json:"taskId"`
	SourceAgentID   string        `json:"sourceAgentId"`
	TargetAgentID   string        `json:"targetAgentId"`
	LeaseTTL        time.Duration `json:"-"`
	LeaseTTLSeconds int           `json:"leaseTtlSeconds,omitempty"`
}

// TTL resolves the explicit Go duration or JSON seconds to a positive TTL.
func (r HandoffRequest) TTL() time.Duration {
	if r.LeaseTTL > 0 {
		return r.LeaseTTL
	}
	if r.LeaseTTLSeconds > 0 {
		return time.Duration(r.LeaseTTLSeconds) * time.Second
	}
	return DefaultLeaseTTL
}

// PreviewResult is the trimmed checklist and deadline summary shown before
// a formal delegation run is allocated.
type PreviewResult struct {
	TaskID                 string                 `json:"taskId"`
	SourceAgentID          string                 `json:"sourceAgentId"`
	TargetAgentID          string                 `json:"targetAgentId"`
	NextRunNumber          int64                  `json:"nextRunNumber"`
	GeneratedAt            time.Time              `json:"generatedAt"`
	LeaseTTL               time.Duration          `json:"leaseTtl"`
	ProposedLeaseExpiresAt time.Time              `json:"proposedLeaseExpiresAt"`
	Items                  []domain.ChecklistItem `json:"items"`
	Excluded               []domain.Exclusion     `json:"excluded"`
	EligibleCount          int                    `json:"eligibleCount"`
	ExcludedCount          int                    `json:"excludedCount"`
}

// PreviewHandoff computes the trimmed accessible-memory checklist without
// allocating a run number or persisting anything.
func (s *Service) PreviewHandoff(req HandoffRequest) (*PreviewResult, error) {
	if err := requireActor(req.Actor); err != nil {
		return nil, err
	}
	now := s.Now()
	ttl := req.TTL()
	var result *PreviewResult
	err := s.store.View(func(d *domain.Data) error {
		items, excluded, err := buildChecklist(d, req, now, ttl)
		if err != nil {
			return err
		}
		result = &PreviewResult{
			TaskID:                 req.TaskID,
			SourceAgentID:          req.SourceAgentID,
			TargetAgentID:          req.TargetAgentID,
			NextRunNumber:          d.Meta.RunSequence + 1,
			GeneratedAt:            now,
			LeaseTTL:               ttl,
			ProposedLeaseExpiresAt: now.Add(ttl),
			Items:                  items,
			Excluded:               excluded,
			EligibleCount:          len(items),
			ExcludedCount:          len(excluded),
		}
		return nil
	})
	return result, err
}

func buildChecklist(d *domain.Data, req HandoffRequest, now time.Time, ttl time.Duration) (
	[]domain.ChecklistItem, []domain.Exclusion, error) {
	if req.TaskID == "" {
		return nil, nil, validationError("taskId is required")
	}
	if req.SourceAgentID == "" || req.TargetAgentID == "" {
		return nil, nil, validationError("sourceAgentId and targetAgentId are required")
	}
	source := findAgent(d, req.SourceAgentID)
	if source == nil {
		return nil, nil, notFound("source agent", req.SourceAgentID)
	}
	target := findAgent(d, req.TargetAgentID)
	if target == nil {
		return nil, nil, notFound("target agent", req.TargetAgentID)
	}
	if source.Status != "active" || target.Status != "active" {
		return nil, nil, conflictError("agents %q and %q must be active", source.ID, target.ID)
	}

	memories := append([]domain.Memory(nil), d.Memories...)
	sort.SliceStable(memories, func(i, j int) bool { return memories[i].ID < memories[j].ID })

	items := make([]domain.ChecklistItem, 0)
	excluded := make([]domain.Exclusion, 0)
	for _, memory := range memories {
		if reason := exclusionReason(memory, req.TaskID, target, now); reason != "" {
			excluded = append(excluded, domain.Exclusion{
				MemoryID: memory.ID, Title: memory.Title, Reason: reason,
				Source: memory.Source, At: now,
			})
			continue
		}
		deadline := memory.RetentionExpiresAt
		if deadline.IsZero() {
			deadline = now.Add(ttl)
		}
		items = append(items, domain.ChecklistItem{
			ID:                   fmt.Sprintf("item-%s", memory.ID),
			Sequence:             len(items) + 1,
			MemoryID:             memory.ID,
			MemoryVersion:        memory.Version,
			Title:                memory.Title,
			Summary:              memory.Summary,
			Classification:       memory.Classification,
			Scopes:               append([]string(nil), memory.Scopes...),
			Source:               memory.Source,
			Deadline:             deadline,
			ConfirmationDeadline: now.Add(ConfirmationWindow),
			Required:             true,
			Status:               domain.ItemPending,
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Deadline.Equal(items[j].Deadline) {
			return items[i].MemoryID < items[j].MemoryID
		}
		return items[i].Deadline.Before(items[j].Deadline)
	})
	for i := range items {
		items[i].Sequence = i + 1
	}
	return items, excluded, nil
}

func exclusionReason(memory domain.Memory, taskID string, target *domain.Agent, now time.Time) string {
	if memory.Status == domain.MemoryRevoked {
		return "memory_revoked"
	}
	if memory.Status != domain.MemoryActive {
		return "memory_inactive"
	}
	if !memory.RetentionExpiresAt.IsZero() && !now.Before(memory.RetentionExpiresAt) {
		return "memory_expired"
	}
	if memory.TaskID != taskID {
		return "outside_task"
	}
	if memory.Classification == domain.ClassificationRestricted && !agentHasCapability(target, "security:restricted") {
		return "restricted_memory_not_authorized"
	}
	return ""
}

func agentHasCapability(agent *domain.Agent, capability string) bool {
	if agent == nil {
		return false
	}
	for _, cap := range agent.Capabilities {
		if cap == "*" || cap == capability {
			return true
		}
	}
	return false
}

func findAgent(d *domain.Data, id string) *domain.Agent {
	for i := range d.Agents {
		if d.Agents[i].ID == id {
			return &d.Agents[i]
		}
	}
	return nil
}

func allRequiredConfirmed(h *domain.Handoff) bool {
	if len(h.Checklist) == 0 {
		return false
	}
	for _, item := range h.Checklist {
		if item.Required && item.Status != domain.ItemConfirmed {
			return false
		}
	}
	return true
}

func isTerminalStatus(status string) bool {
	return status == domain.HandoffFailed || status == domain.HandoffCompleted || status == domain.HandoffRevoked
}
