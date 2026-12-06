package service

import (
	"feedback/deckpatch/internal/domain"
	"feedback/deckpatch/internal/store"
)

func (s *Service) loadDecks() ([]*domain.Deck, error) {
	return store.Load[*domain.Deck](s.store, store.TableDecks)
}

func (s *Service) saveDecks(decks []*domain.Deck) error {
	return store.Save(s.store, store.TableDecks, decks)
}

func findDeck(decks []*domain.Deck, id string) *domain.Deck {
	for _, d := range decks {
		if d.ID == id {
			return d
		}
	}
	return nil
}

func findPage(deck *domain.Deck, pageID string) *domain.Page {
	for _, p := range deck.Pages {
		if p.ID == pageID {
			return p
		}
	}
	return nil
}

func findBox(page *domain.Page, boxID string) *domain.TextBox {
	for i := range page.Boxes {
		if page.Boxes[i].ID == boxID {
			return &page.Boxes[i]
		}
	}
	return nil
}

func (s *Service) findEvidence(evs []domain.Evidence, id string) *domain.Evidence {
	for i := range evs {
		if evs[i].ID == id {
			return &evs[i]
		}
	}
	return nil
}

func (s *Service) findAnnotation(rows []domain.Annotation, id string) *domain.Annotation {
	for i := range rows {
		if rows[i].ID == id {
			return &rows[i]
		}
	}
	return nil
}
