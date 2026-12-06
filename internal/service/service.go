// Package service implements cross-modal search over the local mock corpus,
// grouping hits by modality, issuing receipts and persisting JSON snapshots.
package service

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"multimodal-search/internal/mock"
	"multimodal-search/internal/model"
	"multimodal-search/internal/snapshot"
)

// dynamicConfidence is assigned to associations derived at query time from
// exact content matches that were not pre-seeded in the mock fixture.
const dynamicConfidence = 0.85

// ErrEmptyTerm is returned when the search term is blank.
var ErrEmptyTerm = errors.New("search term must not be empty")

// Hit is one evidence match. Its coordinate is the untouched mock value, so
// every modality preserves its original coordinates.
type Hit struct {
	EvidenceID   string           `json:"evidence_id"`
	AssetID      string           `json:"asset_id"`
	Modality     model.Modality   `json:"modality"`
	Term         string           `json:"term"`
	MatchKind    model.MatchKind  `json:"match_kind"`
	EditDistance int              `json:"edit_distance"`
	Coordinate   model.Coordinate `json:"coordinate"`
}

// Receipt acknowledges a query and records how it was resolved.
type Receipt struct {
	QueryID                         string    `json:"query_id"`
	Sequence                        int       `json:"sequence"`
	Term                            string    `json:"term"`
	Modalities                      []string  `json:"modalities"`
	RequestedAt                     time.Time `json:"requested_at"`
	ExactHitCount                   int       `json:"exact_hit_count"`
	SimilarHitCount                 int       `json:"similar_hit_count"`
	SimilarExcludedFromAssociations bool      `json:"similar_excluded_from_associations"`
	SnapshotPath                    string    `json:"snapshot_path"`
}

// AssociationView is a cross-modal link with its confidence and the modalities
// it spans, as included in a search response.
type AssociationView struct {
	ID          string           `json:"id"`
	Term        string           `json:"term"`
	Basis       string           `json:"basis"`
	Confidence  float64          `json:"confidence"`
	EvidenceIDs []string         `json:"evidence_ids"`
	Modalities  []model.Modality `json:"modalities"`
}

// SearchResult groups hits per modality. Exact and similar matches are kept in
// separate maps so modalities are never interleaved and lexical proximity can
// never masquerade as content correspondence.
type SearchResult struct {
	Receipt      Receipt                  `json:"receipt"`
	Hits         map[model.Modality][]Hit `json:"hits_by_modality"`
	SimilarHits  map[model.Modality][]Hit `json:"similar_hits_by_modality"`
	Associations []AssociationView        `json:"cross_modal_associations"`
}

type evidenceLocation struct {
	asset    *mock.Asset
	evidence *model.Evidence
}

// Service is a concurrency-safe in-memory search service backed by local mock
// data. All state lives behind a single RWMutex.
type Service struct {
	mu           sync.Mutex
	corpus       *mock.Corpus
	assets       map[string]*mock.Asset
	evidence     map[string]evidenceLocation
	associations map[string]*mock.Association
	snapshotsDir string
	now          func() time.Time
	sequence     int
}

// New builds a service over corpus and persists snapshots under snapshotsDir.
func New(corpus *mock.Corpus, snapshotsDir string) (*Service, error) {
	svc := &Service{
		corpus:       corpus,
		assets:       make(map[string]*mock.Asset),
		evidence:     make(map[string]evidenceLocation),
		associations: make(map[string]*mock.Association),
		snapshotsDir: snapshotsDir,
		now:          time.Now,
	}
	if err := snapshot.EnsureDir(snapshotsDir); err != nil {
		return nil, err
	}
	for i := range corpus.Assets {
		asset := &corpus.Assets[i]
		svc.assets[asset.ID] = asset
		for j := range asset.Evidence {
			svc.evidence[asset.Evidence[j].ID] = evidenceLocation{
				asset:    asset,
				evidence: &asset.Evidence[j],
			}
		}
	}
	for i := range corpus.Associations {
		asn := &corpus.Associations[i]
		svc.associations[asn.ID] = asn
	}
	return svc, nil
}

// Search resolves term against every modality. Results are grouped by
// modality, each carrying a receipt, and the whole answer is snapshotted to
// disk as JSON.
func (s *Service) Search(term string) (*SearchResult, error) {
	if model.NormalizedTerm(term) == "" {
		return nil, ErrEmptyTerm
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.sequence++
	result := &SearchResult{
		Hits:        make(map[model.Modality][]Hit),
		SimilarHits: make(map[model.Modality][]Hit),
	}

	for i := range s.corpus.Assets {
		asset := &s.corpus.Assets[i]
		for j := range asset.Evidence {
			ev := &asset.Evidence[j]
			kind, matched := model.ClassifyMatch(term, ev.Term)
			if !matched {
				continue
			}
			hit := Hit{
				EvidenceID:   ev.ID,
				AssetID:      asset.ID,
				Modality:     asset.Modality,
				Term:         ev.Term,
				MatchKind:    kind,
				EditDistance: model.Distance(term, ev.Term),
				Coordinate:   ev.Coordinate,
			}
			if kind == model.MatchExact {
				result.Hits[asset.Modality] = append(result.Hits[asset.Modality], hit)
			} else {
				result.SimilarHits[asset.Modality] = append(result.SimilarHits[asset.Modality], hit)
			}
		}
	}

	result.Associations = s.associationsFor(term, result.Hits)

	requestedAt := s.now()
	queryID := newID("q")
	receipt := Receipt{
		QueryID:                         queryID,
		Sequence:                        s.sequence,
		Term:                            term,
		Modalities:                      modalityNames(),
		RequestedAt:                     requestedAt,
		SimilarExcludedFromAssociations: true,
	}
	for _, hits := range result.Hits {
		receipt.ExactHitCount += len(hits)
	}
	for _, hits := range result.SimilarHits {
		receipt.SimilarHitCount += len(hits)
	}

	path := snapshot.SearchPath(s.snapshotsDir, queryID, requestedAt)
	receipt.SnapshotPath = path
	result.Receipt = receipt

	if err := snapshot.WriteAtomic(path, result); err != nil {
		return nil, fmt.Errorf("persist search snapshot: %w", err)
	}
	return result, nil
}

// associationsFor combines seeded mock associations that still resolve after
// deletions with dynamically derived links built only from exact content
// matches spanning two or more modalities.
func (s *Service) associationsFor(term string, exact map[model.Modality][]Hit) []AssociationView {
	query := model.NormalizedTerm(term)
	seededTerms := make(map[string]struct{})
	var views []AssociationView

	for _, asn := range s.associations {
		if model.NormalizedTerm(asn.Term) != query {
			continue
		}
		seededTerms[query] = struct{}{}
		view, ok := s.viewOf(asn)
		if ok {
			views = append(views, view)
		}
	}

	if _, seeded := seededTerms[query]; !seeded {
		perModality := map[model.Modality][]string{}
		for _, modality := range model.OrderedModalities {
			for _, hit := range exact[modality] {
				if model.NormalizedTerm(hit.Term) == query {
					perModality[modality] = append(perModality[modality], hit.EvidenceID)
				}
			}
		}
		if len(perModality) >= 2 {
			var evidenceIDs []string
			var modalities []model.Modality
			for _, modality := range model.OrderedModalities {
				if ids, ok := perModality[modality]; ok {
					modalities = append(modalities, modality)
					evidenceIDs = append(evidenceIDs, ids...)
				}
			}
			sort.Strings(evidenceIDs)
			views = append(views, AssociationView{
				ID:          "asn-derived-" + query,
				Term:        term,
				Basis:       "content-derived",
				Confidence:  dynamicConfidence,
				EvidenceIDs: evidenceIDs,
				Modalities:  modalities,
			})
		}
	}

	sort.Slice(views, func(i, j int) bool { return views[i].ID < views[j].ID })
	return views
}

// viewOf renders a stored association, dropping it if deletions have pruned it
// below the two-modality cross-modal threshold.
func (s *Service) viewOf(asn *mock.Association) (AssociationView, bool) {
	view := AssociationView{
		ID:         asn.ID,
		Term:       asn.Term,
		Basis:      asn.Basis,
		Confidence: asn.Confidence,
	}
	modalitySet := map[model.Modality]struct{}{}
	for _, evID := range asn.EvidenceIDs {
		loc, ok := s.evidence[evID]
		if !ok {
			continue
		}
		view.EvidenceIDs = append(view.EvidenceIDs, evID)
		modalitySet[loc.asset.Modality] = struct{}{}
	}
	if len(view.EvidenceIDs) < 2 || len(modalitySet) < 2 {
		return AssociationView{}, false
	}
	for _, modality := range model.OrderedModalities {
		if _, ok := modalitySet[modality]; ok {
			view.Modalities = append(view.Modalities, modality)
		}
	}
	return view, true
}

func modalityNames() []string {
	names := make([]string, len(model.OrderedModalities))
	for i, modality := range model.OrderedModalities {
		names[i] = string(modality)
	}
	return names
}

func newID(prefix string) string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(buf)
}
