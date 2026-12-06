package service

import (
	"handoff-gateway/internal/domain"
)

// Agent returns a copy of the registered agent catalog.
func (s *Service) Agents() ([]domain.Agent, error) {
	var out []domain.Agent
	err := s.store.View(func(d *domain.Data) error {
		out = append(out, d.Agents...)
		return nil
	})
	return out, err
}

// Memories returns the memory catalog, including trimmed-out records.
func (s *Service) Memories() ([]domain.Memory, error) {
	var out []domain.Memory
	err := s.store.View(func(d *domain.Data) error {
		out = append(out, d.Memories...)
		return nil
	})
	return out, err
}

// Handoffs returns all handoff packages in creation order.
func (s *Service) Handoffs() ([]domain.Handoff, error) {
	var out []domain.Handoff
	err := s.store.View(func(d *domain.Data) error {
		out = append(out, d.Handoffs...)
		return nil
	})
	return out, err
}

// Handoff returns one handoff by ID.
func (s *Service) Handoff(id string) (*domain.Handoff, error) {
	var out *domain.Handoff
	err := s.store.View(func(d *domain.Data) error {
		h := findHandoff(d, id)
		if h == nil {
			return notFound("handoff", id)
		}
		copy := *h
		out = &copy
		return nil
	})
	return out, err
}

// GrantFilter narrows authorization listings.
type GrantFilter struct {
	HandoffID string
	AgentID   string
	MemoryID  string
	TaskID    string
	Status    string
	RunNumber int64
}

// Grants returns authorization records matching filter.
func (s *Service) Grants(filter GrantFilter) ([]domain.Grant, error) {
	var out []domain.Grant
	err := s.store.View(func(d *domain.Data) error {
		for _, g := range d.Grants {
			if filter.HandoffID != "" && g.HandoffID != filter.HandoffID {
				continue
			}
			if filter.AgentID != "" && g.AgentID != filter.AgentID {
				continue
			}
			if filter.MemoryID != "" && g.MemoryID != filter.MemoryID {
				continue
			}
			if filter.TaskID != "" && g.TaskID != filter.TaskID {
				continue
			}
			if filter.Status != "" && g.Status != filter.Status {
				continue
			}
			if filter.RunNumber != 0 && g.RunNumber != filter.RunNumber {
				continue
			}
			out = append(out, g)
		}
		return nil
	})
	return out, err
}

// Leases returns all task leases.
func (s *Service) Leases() ([]domain.Lease, error) {
	var out []domain.Lease
	err := s.store.View(func(d *domain.Data) error {
		out = append(out, d.Leases...)
		return nil
	})
	return out, err
}

// Runs returns all monotonic run records.
func (s *Service) Runs() ([]domain.Run, error) {
	var out []domain.Run
	err := s.store.View(func(d *domain.Data) error {
		out = append(out, d.Runs...)
		return nil
	})
	return out, err
}

// Snapshots returns hash-chained historical snapshots.
func (s *Service) Snapshots() ([]domain.Snapshot, error) {
	var out []domain.Snapshot
	err := s.store.View(func(d *domain.Data) error {
		out = append(out, d.Snapshots...)
		return nil
	})
	return out, err
}

// Events returns audit events in sequence order.
func (s *Service) Events() ([]domain.Event, error) {
	var out []domain.Event
	err := s.store.View(func(d *domain.Data) error {
		out = append(out, d.Events...)
		return nil
	})
	return out, err
}
