package service

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"multimodal-search/internal/mock"
	"multimodal-search/internal/model"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	corpus, err := mock.Load(filepath.Join("..", "..", "testdata", "mock_samples.json"))
	if err != nil {
		t.Fatalf("load mock: %v", err)
	}
	svc, err := New(corpus, t.TempDir())
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	svc.now = func() time.Time {
		return time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC)
	}
	return svc
}

func TestSearchGroupsByModalityAndKeepsCoordinates(t *testing.T) {
	svc := newTestService(t)
	result, err := svc.Search("lighthouse")
	if err != nil {
		t.Fatalf("search: %v", err)
	}

	if len(result.Hits) != 3 {
		t.Fatalf("expected hits in 3 modalities, got %d", len(result.Hits))
	}
	for _, modality := range model.OrderedModalities {
		hits := result.Hits[modality]
		if len(hits) != 1 {
			t.Fatalf("modality %s: expected 1 hit, got %d", modality, len(hits))
		}
		for _, hit := range hits {
			if hit.MatchKind != model.MatchExact {
				t.Fatalf("expected exact match, got %s", hit.MatchKind)
			}
			expectedKind := map[model.Modality]model.CoordinateKind{
				model.ModalityImage:    model.CoordSpatial,
				model.ModalityAudio:    model.CoordTemporal,
				model.ModalityDocument: model.CoordDocument,
			}[modality]
			if hit.Coordinate.Kind != expectedKind {
				t.Fatalf("modality %s kept coordinate kind %s, want %s",
					modality, hit.Coordinate.Kind, expectedKind)
			}
		}
	}

	if result.Receipt.ExactHitCount != 3 || result.Receipt.SimilarHitCount != 1 {
		t.Fatalf("unexpected receipt counts: %+v", result.Receipt)
	}
	similar := result.SimilarHits[model.ModalityDocument]
	if len(similar) != 1 || similar[0].EvidenceID != "ev-doc-002" || similar[0].MatchKind != model.MatchSimilar {
		t.Fatalf("lighthouses must be flagged as similar, not content: %+v", result.SimilarHits)
	}
	if result.Receipt.QueryID == "" || result.Receipt.SnapshotPath == "" {
		t.Fatalf("receipt missing query id or snapshot path: %+v", result.Receipt)
	}
	if _, err := os.Stat(result.Receipt.SnapshotPath); err != nil {
		t.Fatalf("snapshot not written: %v", err)
	}

	if len(result.Associations) != 1 || result.Associations[0].ID != "asn-lighthouse" {
		t.Fatalf("unexpected associations: %+v", result.Associations)
	}
	asn := result.Associations[0]
	if asn.Confidence != 0.96 || len(asn.Modalities) != 3 {
		t.Fatalf("association not preserved: %+v", asn)
	}
}

func TestSimilarMatchesNeverBecomeContentMatches(t *testing.T) {
	svc := newTestService(t)
	result, err := svc.Search("ocean")
	if err != nil {
		t.Fatalf("search: %v", err)
	}

	if len(result.Hits[model.ModalityAudio]) != 2 {
		t.Fatalf("ocean should exactly match the two audio ocean evidence, got %+v", result.Hits)
	}
	for _, hit := range result.Hits[model.ModalityAudio] {
		if hit.Term != "ocean" || hit.MatchKind != model.MatchExact {
			t.Fatalf("audio ocean hits must be exact content matches: %+v", hit)
		}
	}
	similarDoc := result.SimilarHits[model.ModalityDocument]
	if len(similarDoc) != 1 || similarDoc[0].EvidenceID != "ev-doc-005" {
		t.Fatalf("document similar hit missing: %+v", result.SimilarHits)
	}
	if result.Receipt.SimilarHitCount != 1 || result.Receipt.SimilarExcludedFromAssociations != true {
		t.Fatalf("receipt must record similar-only handling: %+v", result.Receipt)
	}
	if len(result.Associations) != 0 {
		t.Fatalf("single-modality exact hits plus similar hits must not form associations: %+v", result.Associations)
	}

	if _, err := os.Stat(result.Receipt.SnapshotPath); err != nil {
		t.Fatalf("snapshot missing: %v", err)
	}
}

func TestDerivedAssociationFromExactCrossModalMatches(t *testing.T) {
	svc := newTestService(t)
	result, err := svc.Search("puffin")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(result.Associations) != 1 || result.Associations[0].ID != "asn-puffin" {
		t.Fatalf("expected seeded puffin association, got %+v", result.Associations)
	}

	// "ferry" is only seeded across image+document and has no audio evidence.
	ferry, err := svc.Search("ferry")
	if err != nil {
		t.Fatalf("search ferry: %v", err)
	}
	if len(ferry.Associations) != 1 || len(ferry.Associations[0].Modalities) != 2 {
		t.Fatalf("unexpected ferry association: %+v", ferry.Associations)
	}
}

func TestDeleteUpdatesReferencesAndSnapshots(t *testing.T) {
	svc := newTestService(t)

	del, err := svc.Delete("img-coast-01")
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if len(del.Receipt.RemovedEvidenceIDs) != 2 {
		t.Fatalf("expected 2 removed evidence ids, got %+v", del.Receipt.RemovedEvidenceIDs)
	}
	if _, err := os.Stat(del.Receipt.SnapshotPath); err != nil {
		t.Fatalf("delete snapshot missing: %v", err)
	}

	wantUpdated := map[string]bool{"asn-lighthouse": true, "asn-puffin": true}
	for _, id := range del.Receipt.UpdatedAssociationIDs {
		if !wantUpdated[id] {
			t.Fatalf("unexpected updated association %q", id)
		}
		delete(wantUpdated, id)
	}
	if len(wantUpdated) != 0 {
		t.Fatalf("missing updated associations: %v", wantUpdated)
	}
	for _, id := range del.Receipt.RemovedAssociationIDs {
		t.Fatalf("no association should collapse after one image deletion: %s", id)
	}

	// The remaining lighthouse link spans only audio+document but stays valid.
	remaining := map[string]AssociationView{}
	for _, view := range del.RemainingAssociations {
		remaining[view.ID] = view
	}
	light := remaining["asn-lighthouse"]
	if len(light.EvidenceIDs) != 2 || len(light.Modalities) != 2 {
		t.Fatalf("lighthouse association not pruned correctly: %+v", light)
	}

	// Deleted evidence no longer appears in searches.
	result, err := svc.Search("lighthouse")
	if err != nil {
		t.Fatalf("search after delete: %v", err)
	}
	if _, ok := result.Hits[model.ModalityImage]; ok {
		t.Fatalf("deleted image evidence must not appear in results: %+v", result.Hits)
	}
	if len(result.Hits) != 2 {
		t.Fatalf("expected 2 remaining modalities, got %d", len(result.Hits))
	}

	// Deleting the audio side collapses lighthouse to a single modality.
	second, err := svc.Delete("aud-guide-01")
	if err != nil {
		t.Fatalf("second delete: %v", err)
	}
	found := false
	for _, id := range second.Receipt.RemovedAssociationIDs {
		if id == "asn-lighthouse" {
			found = true
		}
	}
	if !found {
		t.Fatalf("lighthouse association should be removed after collapsing to one modality: %+v", second.Receipt)
	}

	if _, err := svc.Delete("img-coast-01"); !errors.Is(err, ErrAssetNotFound) {
		t.Fatalf("expected ErrAssetNotFound, got %v", err)
	}
}

func TestSearchRejectsEmptyTerm(t *testing.T) {
	svc := newTestService(t)
	if _, err := svc.Search("  "); !errors.Is(err, ErrEmptyTerm) {
		t.Fatalf("expected ErrEmptyTerm, got %v", err)
	}
}

func TestSequenceMonotonicAcrossOperations(t *testing.T) {
	svc := newTestService(t)
	first, _ := svc.Search("lighthouse")
	second, _ := svc.Search("puffin")
	del, _ := svc.Delete("img-harbor-02")
	if second.Receipt.Sequence != first.Receipt.Sequence+1 {
		t.Fatalf("search sequence not monotonic: %d -> %d", first.Receipt.Sequence, second.Receipt.Sequence)
	}
	if del.Receipt.Sequence <= second.Receipt.Sequence {
		t.Fatalf("delete sequence must continue the same counter: %+v", del.Receipt)
	}
}
