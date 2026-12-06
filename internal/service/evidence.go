package service

import (
	"fmt"

	"feedback/deckpatch/internal/domain"
	"feedback/deckpatch/internal/store"
)

// WithdrawEvidence 撤回证据；依赖该证据的页面标记失效，未决批注进入 invalid。
func (s *Service) WithdrawEvidence(evidenceID string) (*domain.Evidence, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	evs, err := store.Load[domain.Evidence](s.store, store.TableEvidence)
	if err != nil {
		return nil, err
	}
	evidence := s.findEvidence(evs, evidenceID)
	if evidence == nil {
		return nil, fmt.Errorf("%w: evidence %s", ErrNotFound, evidenceID)
	}
	evidence.Status = domain.EvidenceWithdrawn
	evidence.UpdatedAt = s.now()
	if err := store.Save(s.store, store.TableEvidence, evs); err != nil {
		return nil, err
	}

	// 关联页面失效。
	decks, err := s.loadDecks()
	if err != nil {
		return nil, err
	}
	affectedPages := map[string]bool{}
	annRows, err := store.Load[domain.Annotation](s.store, store.TableAnnotations)
	if err != nil {
		return nil, err
	}
	for i := range annRows {
		a := &annRows[i]
		if a.EvidenceID != evidenceID {
			continue
		}
		affectedPages[a.DeckID+"/"+a.PageID] = true
		if a.Phase == domain.PhaseReceived || a.Phase == domain.PhaseIngested {
			s.transition(a, domain.PhaseInvalid, "evidence withdrawn: "+evidenceID)
			if a.LeaseID != "" {
				_ = s.releaseLease(a.LeaseID, leaseHolder(a))
			}
		}
	}
	for _, deck := range decks {
		for _, page := range deck.Pages {
			if affectedPages[deck.ID+"/"+page.ID] {
				page.Status = domain.PageInvalid
			}
		}
	}
	if err := s.saveDecks(decks); err != nil {
		return nil, err
	}
	if err := store.Save(s.store, store.TableAnnotations, annRows); err != nil {
		return nil, err
	}
	return evidence, nil
}

// ListEvidence 返回证据注册信息。
func (s *Service) ListEvidence() ([]domain.Evidence, error) {
	return store.Load[domain.Evidence](s.store, store.TableEvidence)
}

// ListSnapshots / ListRollbacks 暴露 JSON 留存内容供审计。
func (s *Service) ListSnapshots() ([]domain.PageSnapshot, error) {
	return store.Load[domain.PageSnapshot](s.store, store.TableSnapshots)
}

func (s *Service) ListRollbacks() ([]domain.RollbackPoint, error) {
	return store.Load[domain.RollbackPoint](s.store, store.TableRollbacks)
}
