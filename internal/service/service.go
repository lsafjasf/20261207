package service

import (
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"memorytrace/internal/domain"
	"memorytrace/internal/mock"
	"memorytrace/internal/store"
)

var (
	ErrNotFound       = errors.New("not found")
	ErrConflict       = errors.New("conflict")
	ErrInvalidRequest = errors.New("invalid request")
	ErrNoValidMemory  = errors.New("no valid memory for question")
)

type Clock interface {
	Now() time.Time
}

type RealClock struct{}

func (RealClock) Now() time.Time { return time.Now() }

type Service struct {
	mu    sync.Mutex
	clock Clock
	store *store.Store
	state *domain.State
	seq   int
}

func New(clock Clock, st *store.Store) (*Service, error) {
	if clock == nil {
		clock = RealClock{}
	}
	if st == nil {
		return nil, errors.New("store is required")
	}
	loaded, err := st.Load()
	if err != nil {
		return nil, err
	}
	s := &Service{clock: clock, store: st, state: loaded, seq: maxCounter(loaded)}
	return s, nil
}

func maxCounter(st *domain.State) int {
	max := 0
	for _, v := range st.Counters {
		if v > max {
			max = v
		}
	}
	return max
}

func (s *Service) nowLocked() time.Time {
	return s.clock.Now()
}

func (s *Service) nextIDLocked(prefix string) string {
	s.seq++
	if s.state.Counters == nil {
		s.state.Counters = map[string]int{}
	}
	s.state.Counters[prefix] = s.seq
	return fmt.Sprintf("%s-%04d", prefix, s.seq)
}

func (s *Service) persistLocked() error {
	if err := s.store.Save(s.state); err != nil {
		return fmt.Errorf("persist state: %w", err)
	}
	return nil
}

func (s *Service) auditLocked(typ, actor, subject, action, reason string, details map[string]any) {
	s.state.Audit = append(s.state.Audit, &domain.AuditEvent{
		ID:      s.nextIDLocked("AUD"),
		Type:    typ,
		Actor:   actor,
		Subject: subject,
		Action:  action,
		Reason:  reason,
		At:      s.nowLocked(),
		Details: details,
	})
}

// SeedMock merges the deterministic fixture into empty or partially seeded
// state. Existing IDs are left untouched so repeated start-up is idempotent.
func (s *Service) SeedMock() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fixture, err := mock.Load()
	if err != nil {
		return 0, err
	}
	now := s.nowLocked()
	added := 0
	for _, src := range fixture.Sources {
		if s.state.Source(src.ID) != nil {
			continue
		}
		cp := *src
		cp.CreatedAt = now
		s.state.Sources = append(s.state.Sources, &cp)
		added++
	}
	for _, mem := range fixture.Memories {
		if s.state.Memory(mem.ID) != nil {
			continue
		}
		cp := *mem
		cp.Keywords = append([]string(nil), mem.Keywords...)
		cp.CreatedAt = now
		s.state.Memories = append(s.state.Memories, &cp)
		added++
	}
	if added == 0 {
		return 0, nil
	}
	s.auditLocked("mock", "system", "local-fixture", "seed", "deterministic local mock", map[string]any{
		"items_added": added,
	})
	if err := s.persistLocked(); err != nil {
		return 0, err
	}
	slog.Info("seeded local mock", "items", added, "state", s.store.Path())
	return added, nil
}

func (s *Service) Sources() []*domain.Source {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*domain.Source, 0, len(s.state.Sources))
	for _, src := range s.state.Sources {
		out = append(out, cloneSource(src))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Service) Source(id string) (*domain.Source, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	src := s.state.Source(id)
	if src == nil {
		return nil, false
	}
	return cloneSource(src), true
}

func (s *Service) Memories(includeRevoked bool) []*domain.Memory {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*domain.Memory, 0, len(s.state.Memories))
	for _, mem := range s.state.Memories {
		if !includeRevoked && mem.Status != domain.MemoryActive {
			continue
		}
		out = append(out, cloneMemory(mem))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Service) Memory(id string) (*domain.Memory, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	mem := s.state.Memory(id)
	if mem == nil {
		return nil, false
	}
	return cloneMemory(mem), true
}

func (s *Service) Answers() []*domain.Answer {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*domain.Answer, 0, len(s.state.Answers))
	for _, a := range s.state.Answers {
		cp := domain.CloneAnswer(*a)
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Service) Answer(id string) (*domain.Answer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.state.Answer(id)
	if a == nil {
		return nil, false
	}
	cp := domain.CloneAnswer(*a)
	return &cp, true
}

func (s *Service) Leases() []*domain.Lease {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*domain.Lease, 0, len(s.state.Leases))
	for _, lease := range s.state.Leases {
		out = append(out, cloneLease(lease))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Service) Archives() []*domain.Archive {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*domain.Archive, 0, len(s.state.Archives))
	for _, archive := range s.state.Archives {
		out = append(out, cloneArchive(archive))
	}
	return out
}

func (s *Service) Regenerations() []*domain.RegenerationRun {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*domain.RegenerationRun, 0, len(s.state.Regenerations))
	for _, run := range s.state.Regenerations {
		out = append(out, cloneRun(run))
	}
	return out
}

func (s *Service) Reviews() []*domain.ReviewEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*domain.ReviewEvent, 0, len(s.state.Reviews))
	for _, ev := range s.state.Reviews {
		out = append(out, cloneReview(ev))
	}
	return out
}

func (s *Service) AuditEvents() []*domain.AuditEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*domain.AuditEvent, 0, len(s.state.Audit))
	for _, ev := range s.state.Audit {
		cp := *ev
		if ev.Details != nil {
			cp.Details = make(map[string]any, len(ev.Details))
			for k, v := range ev.Details {
				cp.Details[k] = v
			}
		}
		out = append(out, &cp)
	}
	return out
}

func (s *Service) StatePath() string { return s.store.Path() }
