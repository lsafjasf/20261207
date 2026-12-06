package service

import (
	"fmt"

	"feedback/deckpatch/internal/domain"
	"feedback/deckpatch/internal/store"
)

// Accept 应用局部补丁：只改目标文本框的多语言文本，保留人工排版。
func (s *Service) Accept(annotationID string) (*domain.Annotation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	annRows, err := store.Load[domain.Annotation](s.store, store.TableAnnotations)
	if err != nil {
		return nil, err
	}
	annotation := s.findAnnotation(annRows, annotationID)
	if annotation == nil {
		return nil, fmt.Errorf("%w: annotation %s", ErrNotFound, annotationID)
	}
	if annotation.Phase != domain.PhaseIngested {
		return nil, fmt.Errorf("%w: cannot accept from phase %s", ErrConflict, annotation.Phase)
	}

	if _, err := s.verifyLease(annotation.LeaseID, leaseHolder(annotation)); err != nil {
		return nil, err
	}

	evs, err := store.Load[domain.Evidence](s.store, store.TableEvidence)
	if err != nil {
		return nil, err
	}
	evidence := s.findEvidence(evs, annotation.EvidenceID)
	if evidence == nil {
		return nil, fmt.Errorf("%w: evidence %s", ErrNotFound, annotation.EvidenceID)
	}
	if evidence.Status == domain.EvidenceWithdrawn {
		return nil, ErrEvidenceGone
	}
	if evidence.Version != annotation.EvidenceVersion {
		return nil, fmt.Errorf("%w: annotation=v%d current=v%d",
			ErrEvidenceStale, annotation.EvidenceVersion, evidence.Version)
	}

	decks, err := s.loadDecks()
	if err != nil {
		return nil, err
	}
	deck := findDeck(decks, annotation.DeckID)
	page := findPage(deck, annotation.PageID)
	if page == nil || page.Status == domain.PageInvalid {
		return nil, ErrPageInvalid
	}
	box := findBox(page, annotation.BoxID)
	if box == nil {
		return nil, fmt.Errorf("%w: box %s", ErrNotFound, annotation.BoxID)
	}

	applyTextPatch(box, annotation)
	page.Version++
	deck.PageVersion++
	annotation.Applied = true

	// 回退点：记录应用前的旧版页面快照引用，便于追溯与回滚。
	rollback := domain.RollbackPoint{
		ID:           s.newID("rb"),
		DeckID:       deck.ID,
		PageID:       page.ID,
		AnnotationID: annotation.ID,
		SnapshotID:   annotation.SnapshotID,
		Reason:       "before accept: " + annotation.ID,
		CreatedAt:    s.now(),
	}
	rbRows, err := store.Load[domain.RollbackPoint](s.store, store.TableRollbacks)
	if err != nil {
		return nil, err
	}
	rbRows = append(rbRows, rollback)
	if err := store.Save(s.store, store.TableRollbacks, rbRows); err != nil {
		return nil, err
	}
	annotation.RollbackID = rollback.ID

	s.transition(annotation, domain.PhaseAccepted, "local patch applied; manual layout preserved")

	if err := s.saveDecks(decks); err != nil {
		return nil, err
	}
	if err := store.Save(s.store, store.TableAnnotations, annRows); err != nil {
		return nil, err
	}
	if err := s.releaseLease(annotation.LeaseID, leaseHolder(annotation)); err != nil {
		return nil, err
	}
	return annotation, nil
}

// Reject 拒绝批注：从快照恢复整页，并核对阶段状态与资源租约。
func (s *Service) Reject(annotationID, reason string) (*domain.Annotation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	annRows, err := store.Load[domain.Annotation](s.store, store.TableAnnotations)
	if err != nil {
		return nil, err
	}
	annotation := s.findAnnotation(annRows, annotationID)
	if annotation == nil {
		return nil, fmt.Errorf("%w: annotation %s", ErrNotFound, annotationID)
	}
	if annotation.Phase != domain.PhaseIngested {
		return nil, fmt.Errorf("%w: cannot reject from phase %s", ErrConflict, annotation.Phase)
	}
	if _, err := s.verifyLease(annotation.LeaseID, leaseHolder(annotation)); err != nil {
		return nil, err
	}

	snapshots, err := store.Load[domain.PageSnapshot](s.store, store.TableSnapshots)
	if err != nil {
		return nil, err
	}
	var snapshot *domain.PageSnapshot
	for i := range snapshots {
		if snapshots[i].ID == annotation.SnapshotID {
			snapshot = &snapshots[i]
			break
		}
	}
	if snapshot == nil {
		return nil, fmt.Errorf("%w: snapshot %s", ErrNotFound, annotation.SnapshotID)
	}

	decks, err := s.loadDecks()
	if err != nil {
		return nil, err
	}
	deck := findDeck(decks, annotation.DeckID)
	page := findPage(deck, annotation.PageID)
	if page == nil {
		return nil, fmt.Errorf("%w: page %s", ErrNotFound, annotation.PageID)
	}
	restored := snapshot.Page
	*page = restored

	s.transition(annotation, domain.PhaseRejected, "page restored from snapshot: "+reason)

	if err := s.saveDecks(decks); err != nil {
		return nil, err
	}
	if err := store.Save(s.store, store.TableAnnotations, annRows); err != nil {
		return nil, err
	}
	if err := s.releaseLease(annotation.LeaseID, leaseHolder(annotation)); err != nil {
		return nil, err
	}
	return annotation, nil
}

// applyTextPatch 仅写入文本内容；Manual 文本框的 Layout/Style 原样保留。
func applyTextPatch(box *domain.TextBox, a *domain.Annotation) {
	if box.Content == nil {
		box.Content = map[string]string{}
	}
	box.Content[a.Lang] = a.NewText
}

func leaseHolder(a *domain.Annotation) string {
	// 受理时租约由内部 holder 获取并与批注绑定，这里以批注 ID 作为审计持有人。
	return a.ID
}
