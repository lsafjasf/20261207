package service

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"feedback/deckpatch/internal/domain"
	"feedback/deckpatch/internal/store"
)

// 业务错误，HTTP 层据此映射状态码。
var (
	ErrNotFound      = errors.New("target not found")
	ErrConflict      = errors.New("phase conflict")
	ErrEvidenceStale = errors.New("evidence version mismatch")
	ErrEvidenceGone  = errors.New("evidence withdrawn")
	ErrLeaseHeld     = errors.New("resource lease held by another holder")
	ErrLeaseExpired  = errors.New("resource lease expired")
	ErrInvalidLease  = errors.New("resource lease missing or released")
	ErrPageInvalid   = errors.New("page invalidated by evidence withdrawal")
)

// Service 承载批注局部更新的全部用例。
type Service struct {
	store     *store.Store
	leaseTTL  time.Duration
	mu        sync.Mutex
	now       func() time.Time
	idCounter int64
}

func New(st *store.Store, leaseTTL time.Duration) *Service {
	return &Service{store: st, leaseTTL: leaseTTL, now: time.Now}
}

func (s *Service) newID(prefix string) string {
	s.idCounter++
	return fmt.Sprintf("%s-%d-%d", prefix, s.now().UnixNano(), s.idCounter)
}

func (s *Service) transition(a *domain.Annotation, phase domain.Phase, detail string) {
	a.Phase = phase
	a.UpdatedAt = s.now()
	a.Events = append(a.Events, domain.PhaseEvent{Phase: phase, At: s.now(), Detail: detail})
}

// ---- 只读查询 ----

func (s *Service) ListDecks() ([]*domain.Deck, error) {
	s.store.RLock()
	defer s.store.RUnlock()
	return s.loadDecks()
}

func (s *Service) GetDeck(id string) (*domain.Deck, error) {
	s.store.RLock()
	defer s.store.RUnlock()
	decks, err := s.loadDecks()
	if err != nil {
		return nil, err
	}
	for _, d := range decks {
		if d.ID == id {
			return d, nil
		}
	}
	return nil, ErrNotFound
}

func (s *Service) ListAnnotations(deckID string) ([]domain.Annotation, error) {
	rows, err := store.Load[domain.Annotation](s.store, store.TableAnnotations)
	if err != nil {
		return nil, err
	}
	if deckID == "" {
		return rows, nil
	}
	out := make([]domain.Annotation, 0, len(rows))
	for _, a := range rows {
		if a.DeckID == deckID {
			out = append(out, a)
		}
	}
	return out, nil
}

func (s *Service) GetAnnotation(id string) (*domain.Annotation, error) {
	rows, err := store.Load[domain.Annotation](s.store, store.TableAnnotations)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if rows[i].ID == id {
			return &rows[i], nil
		}
	}
	return nil, ErrNotFound
}
