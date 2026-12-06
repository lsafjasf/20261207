package service

import (
	"encoding/json"
	"fmt"
	"os"

	"feedback/deckpatch/internal/domain"
	"feedback/deckpatch/internal/store"
)

// MockAnnotation 是本地 mock 文件中的多语言批注条目。
type MockAnnotation struct {
	DeckID          string            `json:"deckId"`
	PageID          string            `json:"pageId"`
	BoxID           string            `json:"boxId"`
	EvidenceID      string            `json:"evidenceId"`
	EvidenceVersion int               `json:"evidenceVersion"`
	Lang            string            `json:"lang"`
	NewText         string            `json:"newText"`
	I18n            map[string]string `json:"i18n,omitempty"`
}

// IngestRequest 指定从哪个本地 mock 文件读取哪条批注。
type IngestRequest struct {
	MockFile string `json:"mockFile"`
	Index    int    `json:"index"`
	Lang     string `json:"lang"`
}

// LoadMockAnnotations 从本地 JSON 文件读取多语言批注。
func LoadMockAnnotations(path string) ([]MockAnnotation, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read mock file: %w", err)
	}
	var rows []MockAnnotation
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("decode mock file: %w", err)
	}
	return rows, nil
}

func pickText(m MockAnnotation, lang string) string {
	if lang == "" {
		lang = m.Lang
	}
	if m.I18n != nil {
		if text, ok := m.I18n[lang]; ok {
			return text
		}
	}
	return m.NewText
}

// Ingest 是带阶段状态的受理入口：定位变更、校验证据、获取租约、留存快照。
func (s *Service) Ingest(req IngestRequest) (*domain.Annotation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	mocks, err := LoadMockAnnotations(req.MockFile)
	if err != nil {
		return nil, err
	}
	if req.Index < 0 || req.Index >= len(mocks) {
		return nil, fmt.Errorf("%w: mock index %d", ErrNotFound, req.Index)
	}
	mock := mocks[req.Index]
	lang := req.Lang
	if lang == "" {
		lang = mock.Lang
	}

	decks, err := s.loadDecks()
	if err != nil {
		return nil, err
	}
	deck := findDeck(decks, mock.DeckID)
	if deck == nil {
		return nil, fmt.Errorf("%w: deck %s", ErrNotFound, mock.DeckID)
	}
	page := findPage(deck, mock.PageID)
	if page == nil {
		return nil, fmt.Errorf("%w: page %s", ErrNotFound, mock.PageID)
	}
	if page.Status == domain.PageInvalid {
		return nil, ErrPageInvalid
	}
	box := findBox(page, mock.BoxID)
	if box == nil {
		return nil, fmt.Errorf("%w: box %s", ErrNotFound, mock.BoxID)
	}

	evs, err := store.Load[domain.Evidence](s.store, store.TableEvidence)
	if err != nil {
		return nil, err
	}
	evidence := s.findEvidence(evs, mock.EvidenceID)
	if evidence == nil {
		return nil, fmt.Errorf("%w: evidence %s", ErrNotFound, mock.EvidenceID)
	}
	if evidence.Status == domain.EvidenceWithdrawn {
		return nil, ErrEvidenceGone
	}
	if evidence.Version != mock.EvidenceVersion {
		return nil, fmt.Errorf("%w: annotation=v%d current=v%d",
			ErrEvidenceStale, mock.EvidenceVersion, evidence.Version)
	}

	now := s.now()
	annotation := &domain.Annotation{
		ID:              s.newID("ann"),
		DeckID:          deck.ID,
		PageID:          page.ID,
		BoxID:           box.ID,
		EvidenceID:      evidence.ID,
		EvidenceVersion: evidence.Version,
		Lang:            lang,
		NewText:         pickText(mock, lang),
		Source:          req.MockFile,
		Phase:           domain.PhaseReceived,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	lease, err := s.acquireLease(deck.ID, page.ID, annotation.ID)
	if err != nil {
		return nil, err
	}
	annotation.LeaseID = lease.ID
	annotation.Events = append(annotation.Events,
		domain.PhaseEvent{Phase: domain.PhaseReceived, At: now, Detail: "loaded from local mock"})

	// 留存受理前整页快照，作为拒绝后的恢复来源。
	snapshot := domain.PageSnapshot{
		ID:           s.newID("snap"),
		DeckID:       deck.ID,
		PageID:       page.ID,
		AnnotationID: annotation.ID,
		Page:         clonePage(page),
		CreatedAt:    now,
	}
	snapshots, err := store.Load[domain.PageSnapshot](s.store, store.TableSnapshots)
	if err != nil {
		return nil, err
	}
	snapshots = append(snapshots, snapshot)
	if err := store.Save(s.store, store.TableSnapshots, snapshots); err != nil {
		return nil, err
	}
	annotation.SnapshotID = snapshot.ID

	s.transition(annotation, domain.PhaseIngested,
		fmt.Sprintf("located %s/%s against %s v%d", page.ID, box.ID, evidence.ID, evidence.Version))

	rows, err := store.Load[domain.Annotation](s.store, store.TableAnnotations)
	if err != nil {
		return nil, err
	}
	rows = append(rows, *annotation)
	if err := store.Save(s.store, store.TableAnnotations, rows); err != nil {
		return nil, err
	}
	return annotation, nil
}

func clonePage(p *domain.Page) domain.Page {
	cp := *p
	cp.Boxes = make([]domain.TextBox, len(p.Boxes))
	for i, b := range p.Boxes {
		cb := b
		if b.Content != nil {
			cb.Content = make(map[string]string, len(b.Content))
			for k, v := range b.Content {
				cb.Content[k] = v
			}
		}
		cp.Boxes[i] = cb
	}
	return cp
}
