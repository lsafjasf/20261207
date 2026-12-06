package interest

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Sentinel errors map to specific HTTP status codes at the API layer.
var (
	ErrItemNotFound    = errors.New("interest item not found")
	ErrWrongUser       = errors.New("item belongs to another user")
	ErrPhaseConflict   = errors.New("operation not allowed in current phase")
	ErrLeaseNotFound   = errors.New("lease not found")
	ErrNoAuthorizedTag = errors.New("no authorized tags available")
)

// Service owns the consent state machine. Every mutating call holds the
// mutex for the full duration and persists before returning, so the JSON
// journal is always consistent with memory.
type Service struct {
	mu      sync.Mutex
	store   *FileStore
	clock   Clock
	evider  MockEvidenceSource
	journal *ConsentJournal
}

func NewService(store *FileStore, clock Clock) (*Service, error) {
	if clock == nil {
		clock = SystemClock{}
	}
	j, err := store.Load()
	if err != nil {
		return nil, err
	}
	return &Service{store: store, clock: clock, journal: j}, nil
}

func (s *Service) nextSeqLocked() int {
	s.journal.Sequence++
	return s.journal.Sequence
}

func (s *Service) idLocked(prefix string) string {
	return fmt.Sprintf("%s-%06d", prefix, s.nextSeqLocked())
}

func (s *Service) persistLocked() error { return s.store.Save(s.journal) }

// InferenceResult is what an inference round returns: new pending items and
// any tags that were skipped because an active item already exists.
type InferenceResult struct {
	Round   int      `json:"round"`
	Items   []Item   `json:"items"`
	Deduped []string `json:"dedupedTags,omitempty"`
}

// Infer runs the local mock evidence source and opens one item per tag.
// Items always start in PhaseInferred: nothing here grants any permission.
func (s *Service) Infer(userID string, round, limit int) (InferenceResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	evidences := s.evider.Collect(userID, round, limit)
	now := s.clock.Now()
	res := InferenceResult{Round: round}

	existing := map[string]bool{}
	for _, it := range s.journal.Items {
		if it.UserID == userID && it.Phase != PhaseRevoked {
			existing[it.Tag] = true
		}
	}

	seen := map[string]bool{}
	for _, ev := range evidences {
		tag := tagFromSignal(ev.Signal)
		if seen[tag] {
			continue
		}
		seen[tag] = true
		if existing[tag] {
			res.Deduped = append(res.Deduped, tag)
			continue
		}
		item := &Item{
			ID:         s.idLocked("tag"),
			UserID:     userID,
			Tag:        tag,
			Phase:      PhaseInferred,
			Evidences:  []Evidence{ev},
			InferredAt: now,
			UpdatedAt:  now,
		}
		s.journal.Items[item.ID] = item
		res.Items = append(res.Items, *item)
	}
	if err := s.persistLocked(); err != nil {
		return InferenceResult{}, err
	}
	return res, nil
}

func tagFromSignal(signal string) string {
	if i := strings.LastIndex(signal, "->"); i >= 0 {
		return signal[i+2:]
	}
	return signal
}

// ListItems returns a user's items ordered by inference time then ID.
func (s *Service) ListItems(userID string) []Item {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Item
	for _, it := range s.journal.Items {
		if it.UserID == userID {
			out = append(out, *it)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].InferredAt.Equal(out[j].InferredAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].InferredAt.Before(out[j].InferredAt)
	})
	return out
}

func (s *Service) ownedItemLocked(itemID, userID string) (*Item, error) {
	it, ok := s.journal.Items[itemID]
	if !ok {
		return nil, ErrItemNotFound
	}
	if it.UserID != userID {
		return nil, ErrWrongUser
	}
	return it, nil
}

// CacheVersion exposes the current personalization-cache generation.
// Clients must refetch when it changes; revocation bumps it synchronously.
func (s *Service) CacheVersion() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.journal.CacheVersion
}

// allowTransition encodes the staged state machine. Revoked is terminal.
func allowTransition(from, to Phase) bool {
	switch to {
	case PhaseAuthorized:
		return from == PhaseInferred || from == PhaseDisabled
	case PhaseEnabled:
		return from == PhaseAuthorized || from == PhaseDisabled
	case PhaseDisabled:
		return from == PhaseEnabled
	case PhaseRevoked:
		return from == PhaseInferred || from == PhaseAuthorized ||
			from == PhaseEnabled || from == PhaseDisabled
	default:
		return false
	}
}
