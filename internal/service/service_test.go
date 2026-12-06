package service

import (
	"errors"
	"testing"
	"time"

	"feedback/deckpatch/internal/domain"
	"feedback/deckpatch/internal/store"
)

func newTestService(t *testing.T, ttl time.Duration) *Service {
	t.Helper()
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	svc := New(st, ttl)
	if err := svc.Seed("../../testdata/seed/deck.json", "../../testdata/seed/evidence.json"); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return svc
}

const mockPath = "../../testdata/mock/annotations.json"

func TestIngestAccept_PreservesManualLayout(t *testing.T) {
	svc := newTestService(t, time.Minute)

	ann, err := svc.Ingest(IngestRequest{MockFile: mockPath, Index: 0, Lang: "zh"})
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	if ann.Phase != domain.PhaseIngested {
		t.Fatalf("phase = %s, want ingested", ann.Phase)
	}
	if ann.SnapshotID == "" || ann.LeaseID == "" {
		t.Fatal("snapshot and lease must be recorded during ingest")
	}

	before, _ := svc.GetDeck("deck-1")
	page1 := findPage(before, "page-1")
	boxBefore := findBox(page1, "box-kpi")
	layoutBefore := boxBefore.Layout

	if _, err := svc.Accept(ann.ID); err != nil {
		t.Fatalf("accept: %v", err)
	}

	after, _ := svc.GetDeck("deck-1")
	pageAfter := findPage(after, "page-1")
	boxAfter := findBox(pageAfter, "box-kpi")
	if got := boxAfter.Content["zh"]; got != "营收增长 12%" {
		t.Fatalf("content = %q", got)
	}
	if boxAfter.Layout != layoutBefore {
		t.Fatalf("layout changed: %+v -> %+v", layoutBefore, boxAfter.Layout)
	}
	if pageAfter.Version != page1.Version+1 {
		t.Fatalf("page version not incremented")
	}

	got, err := svc.GetAnnotation(ann.ID)
	if err != nil {
		t.Fatalf("get annotation: %v", err)
	}
	if got.Phase != domain.PhaseAccepted || !got.Applied {
		t.Fatalf("annotation not accepted: %+v", got)
	}

	leases, _ := svc.ListLeases()
	for _, l := range leases {
		if l.ID == ann.LeaseID && !l.Released {
			t.Fatal("lease must be released after accept")
		}
	}
	rollbacks, _ := svc.ListRollbacks()
	if len(rollbacks) != 1 {
		t.Fatalf("rollback points = %d, want 1", len(rollbacks))
	}
}

func TestReject_RestoresSnapshotAndChecksLease(t *testing.T) {
	svc := newTestService(t, time.Minute)

	ann, err := svc.Ingest(IngestRequest{MockFile: mockPath, Index: 2, Lang: "en"})
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	original, _ := svc.GetDeck("deck-1")
	originalTitle := findBox(findPage(original, "page-1"), "box-title").Content["en"]

	got, err := svc.Reject(ann.ID, "not approved")
	if err != nil {
		t.Fatalf("reject: %v", err)
	}
	if got.Phase != domain.PhaseRejected {
		t.Fatalf("phase = %s", got.Phase)
	}

	restored, _ := svc.GetDeck("deck-1")
	titleBox := findBox(findPage(restored, "page-1"), "box-title")
	if titleBox.Content["en"] != originalTitle {
		t.Fatalf("page not restored: got %q want %q", titleBox.Content["en"], originalTitle)
	}

	leases, _ := svc.ListLeases()
	for _, l := range leases {
		if l.ID == ann.LeaseID && !l.Released {
			t.Fatal("lease must be released after reject")
		}
	}

	// 已拒绝的批注不能再次接受（阶段状态核对）。
	if _, err := svc.Accept(ann.ID); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected phase conflict, got %v", err)
	}
}

func TestEvidenceWithdraw_InvalidatesPageAndAnnotation(t *testing.T) {
	svc := newTestService(t, time.Minute)
	ann, err := svc.Ingest(IngestRequest{MockFile: mockPath, Index: 1})
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if _, err := svc.WithdrawEvidence("ev-market-share"); err != nil {
		t.Fatalf("withdraw: %v", err)
	}

	updated, err := svc.GetAnnotation(ann.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if updated.Phase != domain.PhaseInvalid {
		t.Fatalf("phase = %s, want invalid", updated.Phase)
	}
	deck, _ := svc.GetDeck("deck-1")
	if findPage(deck, "page-2").Status != domain.PageInvalid {
		t.Fatal("page-2 must be invalid after evidence withdrawal")
	}

	// 失效页面上的新受理应被拒绝。
	if _, err := svc.Ingest(IngestRequest{MockFile: mockPath, Index: 1}); !errors.Is(err, ErrPageInvalid) {
		t.Fatalf("expected page invalid, got %v", err)
	}
}

func TestStaleEvidenceVersionRejected(t *testing.T) {
	svc := newTestService(t, time.Minute)
	evs, _ := svc.ListEvidence()
	for i := range evs {
		if evs[i].ID == "ev-finance-q4" {
			evs[i].Version = 3
		}
	}
	if err := store.Save[domain.Evidence](svc.store, store.TableEvidence, evs); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Ingest(IngestRequest{MockFile: mockPath, Index: 0})
	if !errors.Is(err, ErrEvidenceStale) {
		t.Fatalf("expected stale evidence, got %v", err)
	}
}

func TestExpiredLeaseBlocksDecision(t *testing.T) {
	svc := newTestService(t, 50*time.Millisecond)
	ann, err := svc.Ingest(IngestRequest{MockFile: mockPath, Index: 0})
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	time.Sleep(80 * time.Millisecond)
	if _, err := svc.Accept(ann.ID); !errors.Is(err, ErrLeaseExpired) {
		t.Fatalf("expected expired lease, got %v", err)
	}
}

func TestMultilingualMockSelection(t *testing.T) {
	svc := newTestService(t, time.Minute)
	ann, err := svc.Ingest(IngestRequest{MockFile: mockPath, Index: 0, Lang: "en"})
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	if ann.Lang != "en" || ann.NewText != "Revenue up 12%" {
		t.Fatalf("i18n selection failed: %+v", ann)
	}
}
