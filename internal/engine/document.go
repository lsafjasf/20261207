package engine

import (
	"fmt"
	"sort"

	"ocrfix/internal/domain"
)

// CreateDocumentInput carries the initial OCR result.
type CreateDocumentInput struct {
	Title     string          `json:"title"`
	Fragments []FragmentInput `json:"fragments"`
}

// FragmentInput creates one text fragment.
type FragmentInput struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// CreateDocument stores a fresh OCR document with all fragments at version 1.
func (e *Engine) CreateDocument(in CreateDocumentInput) (*domain.Document, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.ensureArchives(); err != nil {
		return nil, err
	}
	if len(in.Fragments) == 0 {
		return nil, fmt.Errorf("%w: at least one fragment is required", ErrValidation)
	}

	docID := "doc-" + newID()
	now := e.timestamp()
	doc := &domain.Document{
		ID:        docID,
		Title:     in.Title,
		CreatedAt: now,
		UpdatedAt: now,
		Fragments: map[string]*domain.Fragment{},
	}
	seen := map[string]bool{}
	for _, fragIn := range in.Fragments {
		if fragIn.ID == "" || seen[fragIn.ID] {
			return nil, fmt.Errorf("%w: fragment id %q is empty or duplicated", ErrValidation, fragIn.ID)
		}
		seen[fragIn.ID] = true
		kind := fragIn.Kind
		if kind == "" {
			kind = "paragraph"
		}
		doc.Fragments[fragIn.ID] = &domain.Fragment{
			ID:        fragIn.ID,
			Kind:      kind,
			Text:      fragIn.Text,
			Version:   1,
			UpdatedAt: now,
		}
	}
	e.docs[docID] = doc
	e.derived[docID] = []*domain.Derived{}
	if err := e.persistDoc(docID); err != nil {
		return nil, err
	}
	return doc, nil
}

// GetDocument returns a document by ID.
func (e *Engine) GetDocument(docID string) (*domain.Document, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.loadDoc(docID); err != nil {
		return nil, err
	}
	return e.docs[docID], nil
}

// ListDocuments returns all document IDs from the JSON store.
func (e *Engine) ListDocuments() ([]string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	ids, err := e.store.ListDocuments()
	if err != nil {
		return nil, err
	}
	sort.Strings(ids)
	return ids, nil
}

// AddFragment appends a new fragment to an existing document.
func (e *Engine) AddFragment(docID string, in FragmentInput) (*domain.Fragment, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.ensureArchives(); err != nil {
		return nil, err
	}
	if err := e.loadDoc(docID); err != nil {
		return nil, err
	}
	if in.ID == "" {
		return nil, fmt.Errorf("%w: fragment id is required", ErrValidation)
	}
	doc := e.docs[docID]
	if _, exists := doc.Fragments[in.ID]; exists {
		return nil, fmt.Errorf("%w: fragment %q already exists", ErrConflict, in.ID)
	}
	kind := in.Kind
	if kind == "" {
		kind = "paragraph"
	}
	frag := &domain.Fragment{
		ID:        in.ID,
		Kind:      kind,
		Text:      in.Text,
		Version:   1,
		UpdatedAt: e.timestamp(),
	}
	doc.Fragments[in.ID] = frag
	doc.UpdatedAt = frag.UpdatedAt
	if err := e.persistDoc(docID); err != nil {
		return nil, err
	}
	return frag, nil
}

// persistDoc writes one document envelope. Caller must hold e.mu.
func (e *Engine) persistDoc(docID string) error {
	return e.store.SaveDocument(e.docs[docID], e.derived[docID])
}
