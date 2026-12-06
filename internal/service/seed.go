package service

import (
	"encoding/json"
	"os"

	"feedback/deckpatch/internal/domain"
	"feedback/deckpatch/internal/store"
)

// Seed 在 data 目录为空时载入初始演示稿与证据。
func (s *Service) Seed(deckPath, evidencePath string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	decks, err := s.loadDecks()
	if err != nil {
		return err
	}
	if len(decks) == 0 && deckPath != "" {
		raw, err := os.ReadFile(deckPath)
		if err != nil {
			return err
		}
		var deck domain.Deck
		if err := json.Unmarshal(raw, &deck); err != nil {
			return err
		}
		if err := s.saveDecks([]*domain.Deck{&deck}); err != nil {
			return err
		}
	}

	evs, err := store.Load[domain.Evidence](s.store, store.TableEvidence)
	if err != nil {
		return err
	}
	if len(evs) == 0 && evidencePath != "" {
		raw, err := os.ReadFile(evidencePath)
		if err != nil {
			return err
		}
		var rows []domain.Evidence
		if err := json.Unmarshal(raw, &rows); err != nil {
			return err
		}
		if err := store.Save(s.store, store.TableEvidence, rows); err != nil {
			return err
		}
	}
	return nil
}
