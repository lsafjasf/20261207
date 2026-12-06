package routing

import (
	"path/filepath"
	"testing"
	"time"

	"code-routing/internal/domain"
	"code-routing/internal/mockdata"
	"code-routing/internal/store"
)

func newTestService(t *testing.T) (*Service, *domain.FakeClock) {
	t.Helper()
	base := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	clock := domain.NewFakeClock(base)
	corpus, err := mockdata.Load(filepath.Join("..", "..", "mock"))
	if err != nil {
		t.Fatalf("load corpus: %v", err)
	}
	st := store.New(t.TempDir())
	svc, err := New(st, corpus, clock)
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	return svc, clock
}

func TestRouteByServiceAndLanguage(t *testing.T) {
	svc, _ := newTestService(t)

	record, err := svc.Route(QueryRequest{QuestionID: "q-02"})
	if err != nil {
		t.Fatalf("route: %v", err)
	}
	if len(record.Evidence) != 2 {
		t.Fatalf("evidence = %d, want 2", len(record.Evidence))
	}
	for _, ev := range record.Evidence {
		if ev.Language != domain.LangPython {
			t.Fatalf("language = %s, want python", ev.Language)
		}
		if ev.Fingerprint == "" {
			t.Fatal("fingerprint must be populated")
		}
	}
	if !record.Coverage.FullyCovered {
		t.Fatal("python inventory query should be fully covered")
	}
}

func TestMissingImplementationIsGapNotGuess(t *testing.T) {
	svc, _ := newTestService(t)

	record, err := svc.Route(QueryRequest{QuestionID: "q-04"})
	if err != nil {
		t.Fatalf("route: %v", err)
	}
	if len(record.Evidence) != 0 {
		t.Fatalf("evidence = %d, want 0 (no guessing)", len(record.Evidence))
	}
	if record.Coverage.FullyCovered {
		t.Fatal("missing implementation must not be fully covered")
	}
	found := false
	for _, gap := range record.Gaps {
		if gap.Status == domain.GapOpen && gap.Reason != "" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected an open gap for the missing refund implementation")
	}
}

func TestInaccessibleRepoNeverServed(t *testing.T) {
	svc, _ := newTestService(t)

	record, err := svc.Route(QueryRequest{
		Service: "payments", Keywords: []string{"charge"},
	})
	if err != nil {
		t.Fatalf("route: %v", err)
	}
	for _, ev := range record.Evidence {
		if ev.RepoID == "repo-payments-go" {
			t.Fatal("expired-permission repo must not produce evidence")
		}
	}
}

func TestCrossRepoSignatureMismatchPreserved(t *testing.T) {
	svc, _ := newTestService(t)

	record, err := svc.Route(QueryRequest{QuestionID: "q-01"})
	if err != nil {
		t.Fatalf("route: %v", err)
	}
	var mismatch, missingTarget bool
	for _, ref := range record.CrossRefs {
		if ref.ReferenceID == "xref-03" && !ref.SignatureOK {
			mismatch = true
		}
		if ref.ReferenceID == "xref-01" && !ref.TargetAvailable {
			missingTarget = true
		}
	}
	if !mismatch {
		t.Fatal("xref-03 signature mismatch must be preserved")
	}
	if !missingTarget {
		t.Fatal("xref-01 target in revoked-permission repo must be unavailable")
	}
}

func TestRevokeDeletesCacheReleasesLeaseAndInvalidates(t *testing.T) {
	svc, clock := newTestService(t)

	record, err := svc.Route(QueryRequest{QuestionID: "q-01"})
	if err != nil {
		t.Fatalf("route: %v", err)
	}
	lease, err := svc.AcquireLease(AcquireLeaseRequest{
		FragmentID: "frag-go-checkout-01", Holder: "reviewer-a", TTLSeconds: 3600,
	})
	if err != nil {
		t.Fatalf("lease: %v", err)
	}

	result, err := svc.RevokeRepository("repo-checkout-go", "test revoke")
	if err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if !contains(result.DeletedFragments, "frag-go-checkout-01") {
		t.Fatalf("fragment not deleted: %v", result.DeletedFragments)
	}
	if !contains(result.ReleasedLeases, lease.ID) {
		t.Fatalf("lease not released: %v", result.ReleasedLeases)
	}
	if !contains(result.InvalidatedQueries, record.ID) {
		t.Fatalf("query not invalidated: %v", result.InvalidatedQueries)
	}

	frag := svc.State().Fragments["frag-go-checkout-01"]
	if frag.Status != domain.CacheDeleted || frag.Content != "" {
		t.Fatalf("fragment state = %s, want deleted+empty", frag.Status)
	}
	got := svc.State().Leases[lease.ID]
	if got.Status != domain.LeaseReleased || got.ReleasedAt == nil {
		t.Fatalf("lease state = %s, want released", got.Status)
	}

	report := svc.Reconcile()
	if !report.Healthy {
		t.Fatalf("reconcile unhealthy: %+v", report)
	}

	// Leases on deleted fragments are refused even before the sweep.
	if _, err := svc.AcquireLease(AcquireLeaseRequest{
		FragmentID: "frag-go-checkout-01", Holder: "x", TTLSeconds: 60,
	}); err == nil {
		t.Fatal("expected lease refusal on deleted fragment")
	}

	_ = clock
}

func TestLeaseTTLExpiryAndHolderCheck(t *testing.T) {
	svc, clock := newTestService(t)

	lease, err := svc.AcquireLease(AcquireLeaseRequest{
		FragmentID: "frag-py-inventory-01", Holder: "reviewer-b", TTLSeconds: 600,
	})
	if err != nil {
		t.Fatalf("lease: %v", err)
	}
	if _, err := svc.ReleaseLease(lease.ID, "someone-else"); err == nil {
		t.Fatal("wrong holder release must fail")
	}
	clock.Advance(601 * time.Second)
	expired, err := svc.SweepExpiredLeases()
	if err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if !contains(expired, lease.ID) {
		t.Fatalf("lease not swept: %v", expired)
	}
	if svc.State().Leases[lease.ID].Status != domain.LeaseExpired {
		t.Fatal("lease status must be expired")
	}
}

func TestPersistenceReload(t *testing.T) {
	svc, _ := newTestService(t)

	if _, err := svc.Route(QueryRequest{QuestionID: "q-01"}); err != nil {
		t.Fatalf("route: %v", err)
	}
	if _, err := svc.RevokeRepository("repo-notify-rs", "reload test"); err != nil {
		t.Fatalf("revoke: %v", err)
	}

	reloaded, err := New(store.New(svc.Store().Dir()), &mockdata.Corpus{},
		domain.SystemClock{})
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	repo := reloaded.State().Repositories["repo-notify-rs"]
	if repo.Permission != domain.PermRevoked {
		t.Fatalf("permission = %s, want revoked", repo.Permission)
	}
	if len(reloaded.Queries()) == 0 {
		t.Fatal("query records did not survive reload")
	}
	for _, query := range reloaded.Queries() {
		if queryUsesRepo(&query, "repo-notify-rs") && !query.Invalidated {
			t.Fatalf("query %s should be invalidated after reload", query.ID)
		}
	}
}
