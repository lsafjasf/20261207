package routing

import (
	"fmt"
	"sort"
	"strings"

	"code-routing/internal/domain"
	"code-routing/internal/mockdata"
	"code-routing/internal/store"
)

// Service holds the persisted state and routes questions to evidence.
type Service struct {
	store *store.Store
	state *store.State
	clock domain.Clock
}

// New loads state (or seeds it from the local mock corpus on first start).
func New(st *store.Store, corpus *mockdata.Corpus, clock domain.Clock) (*Service, error) {
	state, err := st.Load()
	if err != nil {
		return nil, err
	}
	svc := &Service{store: st, state: state, clock: clock}
	if !state.Seeded {
		if err := svc.seed(corpus); err != nil {
			return nil, err
		}
	}
	return svc, nil
}

// State exposes the aggregate for read-only handlers and tests.
func (s *Service) State() *store.State { return s.state }

// Store exposes the persistence layer.
func (s *Service) Store() *store.Store { return s.store }

func (s *Service) seed(corpus *mockdata.Corpus) error {
	now := s.clock.Now()
	for i := range corpus.Repositories {
		repo := corpus.Repositories[i]
		repo.GrantedAt = now
		s.state.Repositories[repo.ID] = &repo
	}
	for i := range corpus.Fragments {
		frag := corpus.Fragments[i]
		repo := s.state.Repositories[frag.RepoID]
		frag.CachedAt = now
		if repo != nil && repo.Permission != domain.PermGranted {
			// Mock fragments for inaccessible repos are recorded but never
			// served as evidence until access is restored.
			frag.Status = domain.CacheInvalidated
		} else {
			frag.Status = domain.CacheFresh
		}
		s.state.Fragments[frag.ID] = &frag
	}
	s.state.References = corpus.References
	for _, q := range corpus.Questions {
		s.state.Questions[q.ID] = q
	}
	s.state.Seeded = true
	return s.persist()
}

func (s *Service) persist() error {
	return s.store.Save(s.state)
}

func sortedStrings(in map[string]bool) []string {
	out := make([]string, 0, len(in))
	for v := range in {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

func containsFold(haystack []string, needle string) bool {
	for _, h := range haystack {
		if strings.EqualFold(h, needle) {
			return true
		}
	}
	return false
}

func nextID(seq *int, prefix string) string {
	*seq++
	return fmt.Sprintf("%s-%04d", prefix, *seq)
}
