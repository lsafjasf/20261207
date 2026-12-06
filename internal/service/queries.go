package service

import (
	"fmt"
	"sort"
	"strings"

	"memoryreview/internal/domain"
	"memoryreview/internal/mock"
)

// Review returns one reviewer-facing item with top-level source and purpose.
func (s *Service) Review(id string) (ReviewItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	candidate, ok := s.state.Candidates[id]
	if !ok {
		return ReviewItem{}, fmt.Errorf("%w: candidate %s", ErrNotFound, id)
	}
	return reviewItem(candidate), nil
}

// Reviews lists queue items, optionally filtered by queue and status.
func (s *Service) Reviews(queue, status string) []ReviewItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	queue = domain.NormalizeQueue(queue)
	status = normalizeStatusFilter(status)
	items := make([]ReviewItem, 0, len(s.state.Candidates))
	for _, candidate := range s.state.Candidates {
		if queue != "" && candidate.Queue != queue {
			continue
		}
		if status != "" && candidate.Status != status {
			continue
		}
		items = append(items, reviewItem(candidate))
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].ID < items[j].ID
		}
		return items[i].CreatedAt.Before(items[j].CreatedAt)
	})
	return items
}

// Memories lists active long-term preferences.
func (s *Service) Memories() []domain.Memory {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.Memory, 0, len(s.state.Memories))
	for _, memory := range s.state.Memories {
		out = append(out, cloneMemory(memory))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UserID == out[j].UserID {
			return out[i].MemoryKey < out[j].MemoryKey
		}
		return out[i].UserID < out[j].UserID
	})
	return out
}

// Memory looks up the one active version for a user and memory key.
func (s *Service) Memory(userID, memoryKey string) (domain.Memory, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	memory, ok := s.state.Memories[domain.MemoryID(userID, memoryKey)]
	if !ok {
		return domain.Memory{}, fmt.Errorf("%w: memory %s/%s", ErrNotFound, userID, memoryKey)
	}
	return cloneMemory(memory), nil
}

// ReviewRecords lists persisted human decisions for audit.
func (s *Service) ReviewRecords() []domain.ReviewRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.ReviewRecord, 0, len(s.state.Reviews))
	for _, review := range s.state.Reviews {
		out = append(out, *review)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].DecidedAt.Equal(out[j].DecidedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].DecidedAt.Before(out[j].DecidedAt)
	})
	return out
}

// ArchiveRecords returns a durable copy of the append-only archive.
func (s *Service) ArchiveRecords() []domain.ArchiveRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.ArchiveRecord, len(s.archives))
	for i := range s.archives {
		out[i] = cloneArchive(s.archives[i])
	}
	return out
}

// Events returns an audit copy of all workflow events.
func (s *Service) Events() []domain.Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]domain.Event(nil), s.state.Events...)
}

// Quarantines lists quarantined candidates, optionally filtered by status.
func (s *Service) Quarantines(status string) []domain.Quarantine {
	s.mu.Lock()
	defer s.mu.Unlock()
	status = strings.TrimSpace(status)
	out := make([]domain.Quarantine, 0, len(s.state.Quarantines))
	for _, quarantine := range s.state.Quarantines {
		if status != "" && quarantine.Status != status {
			continue
		}
		out = append(out, cloneQuarantine(quarantine))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out
}

// Quarantine returns one quarantined preference.
func (s *Service) Quarantine(id string) (domain.Quarantine, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	quarantine, ok := s.state.Quarantines[id]
	if !ok {
		return domain.Quarantine{}, fmt.Errorf("%w: quarantine %s", ErrNotFound, id)
	}
	return cloneQuarantine(quarantine), nil
}

// MockPreferences lists the local fuzzy fixture.
func (s *Service) MockPreferences() []mock.Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mock == nil {
		return nil
	}
	return s.mock.List()
}

func cloneQuarantine(quarantine *domain.Quarantine) domain.Quarantine {
	copied := *quarantine
	copied.DiffScope.ChangedFields = append([]string(nil), quarantine.DiffScope.ChangedFields...)
	return copied
}

func normalizeStatusFilter(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "", "all":
		return ""
	case "pending":
		return domain.CandidatePending
	case "approved":
		return domain.CandidateApproved
	case "rejected":
		return domain.CandidateRejected
	case "invalidated":
		return domain.CandidateInvalidated
	default:
		return strings.TrimSpace(status)
	}
}
