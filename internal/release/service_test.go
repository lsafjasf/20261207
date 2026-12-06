package release

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestService(t *testing.T) (*Service, *MemoryStore) {
	t.Helper()
	store := &MemoryStore{}
	catalog := MockCatalog(time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC))
	service, err := NewService(catalog, EmptyState(), store)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	service.now = func() time.Time {
		return time.Date(2026, 12, 7, 1, 2, 3, 0, time.UTC)
	}
	counter := 0
	service.newID = func(prefix string) (string, error) {
		counter++
		return fmt.Sprintf("%s%03d", prefix, counter), nil
	}
	return service, store
}

func reviewEntryIDs(review Review) []string {
	ids := make([]string, 0, len(review.Items))
	for _, item := range review.Items {
		ids = append(ids, item.Entry.ID)
	}
	return ids
}

func requireIDs(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("entry ids = %v, want %v", got, want)
	}
}

func TestVisibilityIntersectionByTenantVersionFeatureAndPermission(t *testing.T) {
	service, _ := newTestService(t)

	acme, err := service.BuildReview(ReviewRequest{TenantID: "acme"})
	if err != nil {
		t.Fatalf("build acme review: %v", err)
	}
	requireIDs(t, reviewEntryIDs(acme),
		"diff-0001", "diff-0002", "diff-0003", "diff-0004", "diff-0006", "diff-0007", "diff-0005")

	globex, err := service.BuildReview(ReviewRequest{TenantID: "globex"})
	if err != nil {
		t.Fatalf("build globex review: %v", err)
	}
	requireIDs(t, reviewEntryIDs(globex), "diff-0001", "diff-0002")

	initech, err := service.BuildReview(ReviewRequest{TenantID: "initech"})
	if err != nil {
		t.Fatalf("build initech review: %v", err)
	}
	requireIDs(t, reviewEntryIDs(initech), "diff-0001", "diff-0007", "diff-0008")
}

func TestPermissionScopeIsIntersectedWithTenantPermissions(t *testing.T) {
	service, _ := newTestService(t)
	permissions := []string{"reports:read"}
	review, err := service.BuildReview(ReviewRequest{
		TenantID:    "acme",
		Permissions: &permissions,
	})
	if err != nil {
		t.Fatalf("build restricted review: %v", err)
	}
	requireIDs(t, reviewEntryIDs(review), "diff-0001", "diff-0002", "diff-0004", "diff-0007", "diff-0005")
	requireIDs(t, review.Scope.Permissions, "reports:read")

	empty := []string{}
	zeroScope, err := service.BuildReview(ReviewRequest{TenantID: "globex", Permissions: &empty})
	if err != nil {
		t.Fatalf("build zero-permission review: %v", err)
	}
	requireIDs(t, reviewEntryIDs(zeroScope), "diff-0001")
}

func TestReviewCanBeReadBackItemByItem(t *testing.T) {
	service, _ := newTestService(t)
	review, err := service.BuildReview(ReviewRequest{TenantID: "acme"})
	if err != nil {
		t.Fatalf("build review: %v", err)
	}
	readBack, err := service.GetReview(review.ID)
	if err != nil {
		t.Fatalf("read review: %v", err)
	}
	if readBack.ID != review.ID || len(readBack.Items) != len(review.Items) {
		t.Fatalf("read back review mismatch: %#v", readBack)
	}
	item, err := service.GetReviewItem(review.ID, "diff-0004")
	if err != nil {
		t.Fatalf("read item: %v", err)
	}
	if item.Entry.ID != "diff-0004" {
		t.Fatalf("item id = %q", item.Entry.ID)
	}
	if item.Preview.Title != "Beta report presets" || item.Preview.Body == "" {
		t.Fatalf("unexpected preview: %#v", item.Preview)
	}
	wantURL := "/api/reviews/" + review.ID + "/items/diff-0004"
	if item.PreviewURL != wantURL {
		t.Fatalf("preview url = %q, want %q", item.PreviewURL, wantURL)
	}
}

func TestFutureVersionCannotBePreviewed(t *testing.T) {
	service, _ := newTestService(t)
	_, err := service.BuildReview(ReviewRequest{TenantID: "globex", Version: "1.8.0"})
	var serviceErr *ServiceError
	if !errors.As(err, &serviceErr) || serviceErr.Code != "future_version" {
		t.Fatalf("error = %v, want future_version", err)
	}
}

func TestSentSnapshotIsImmutableAndPersisted(t *testing.T) {
	service, store := newTestService(t)
	review, err := service.BuildReview(ReviewRequest{TenantID: "acme"})
	if err != nil {
		t.Fatalf("build review: %v", err)
	}
	snapshot, err := service.SendReview(review.ID)
	if err != nil {
		t.Fatalf("send review: %v", err)
	}
	if snapshot.Status != "sent" || !snapshot.Immutable || snapshot.Digest == "" {
		t.Fatalf("unexpected snapshot: %#v", snapshot)
	}
	if len(snapshot.Items) != len(review.Items) {
		t.Fatalf("snapshot items = %d, want %d", len(snapshot.Items), len(review.Items))
	}
	if _, ok := store.State.Snapshots[snapshot.ID]; !ok {
		t.Fatalf("snapshot was not passed to persistence layer")
	}
	if store.State.Snapshots[snapshot.ID].Items[0].Entry.ID == "" {
		t.Fatalf("snapshot did not persist full diff entries")
	}

	readBack, err := service.GetSnapshot(snapshot.ID)
	if err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	if readBack.Digest != snapshot.Digest {
		t.Fatalf("snapshot digest changed")
	}
	_, err = service.SendReview(review.ID)
	var serviceErr *ServiceError
	if !errors.As(err, &serviceErr) || serviceErr.Code != "already_sent" {
		t.Fatalf("second send error = %v, want already_sent", err)
	}
}

func TestRetractionIsTenantIsolatedAndPreservesDiff(t *testing.T) {
	service, store := newTestService(t)
	acmeReview, err := service.BuildReview(ReviewRequest{TenantID: "acme"})
	if err != nil {
		t.Fatalf("build acme review: %v", err)
	}
	globexReview, err := service.BuildReview(ReviewRequest{TenantID: "globex"})
	if err != nil {
		t.Fatalf("build globex review: %v", err)
	}
	acmeSnapshot, err := service.SendReview(acmeReview.ID)
	if err != nil {
		t.Fatalf("send acme review: %v", err)
	}
	globexSnapshot, err := service.SendReview(globexReview.ID)
	if err != nil {
		t.Fatalf("send globex review: %v", err)
	}

	_, err = service.Retract(RetractionRequest{
		TenantID:   "globex",
		SnapshotID: acmeSnapshot.ID,
		EntryIDs:   []string{"diff-0001"},
	})
	var serviceErr *ServiceError
	if !errors.As(err, &serviceErr) || serviceErr.Code != "forbidden" {
		t.Fatalf("cross-tenant retraction error = %v, want forbidden", err)
	}

	record, err := service.Retract(RetractionRequest{
		TenantID:   "acme",
		SnapshotID: acmeSnapshot.ID,
		EntryIDs:   []string{"diff-0001"},
		Reason:     "entry replaced by a corrected note",
	})
	if err != nil {
		t.Fatalf("retract acme entry: %v", err)
	}
	if len(record.Diff.Removed) != 1 || record.Diff.Removed[0].Entry.ID != "diff-0001" {
		t.Fatalf("retraction removed diff = %#v", record.Diff.Removed)
	}
	if len(record.Diff.Retained) != len(acmeSnapshot.Items)-1 {
		t.Fatalf("retraction retained %d items, want %d", len(record.Diff.Retained), len(acmeSnapshot.Items)-1)
	}
	if len(store.State.Retractions["acme"]) != 1 {
		t.Fatalf("tenant retraction was not persisted")
	}
	if store.State.Retractions["acme"][0].Diff.Removed[0].Entry.Summary == "" {
		t.Fatalf("retraction did not persist removed diff content")
	}

	snapshotAfter, err := service.GetSnapshot(acmeSnapshot.ID)
	if err != nil {
		t.Fatalf("read sent snapshot after retraction: %v", err)
	}
	if len(snapshotAfter.Items) != len(acmeSnapshot.Items) {
		t.Fatalf("sent snapshot was rewritten by retraction")
	}

	acmeNext, err := service.BuildReview(ReviewRequest{TenantID: "acme"})
	if err != nil {
		t.Fatalf("rebuild acme review: %v", err)
	}
	for _, item := range acmeNext.Items {
		if item.Entry.ID == "diff-0001" {
			t.Fatalf("retracted entry was visible to acme")
		}
	}
	globexNext, err := service.BuildReview(ReviewRequest{TenantID: "globex"})
	if err != nil {
		t.Fatalf("rebuild globex review: %v", err)
	}
	found := false
	for _, item := range globexNext.Items {
		if item.Entry.ID == "diff-0001" {
			found = true
		}
	}
	if !found {
		t.Fatalf("acme retraction removed the entry from globex")
	}
	if globexSnapshot.Status != "sent" {
		t.Fatalf("globex snapshot status = %q", globexSnapshot.Status)
	}

	acmeRecords, err := service.ListRetractions("acme")
	if err != nil || len(acmeRecords) != 1 {
		t.Fatalf("acme retractions = %v, err=%v", acmeRecords, err)
	}
	globexRecords, err := service.ListRetractions("globex")
	if err != nil || len(globexRecords) != 0 {
		t.Fatalf("globex retractions = %v, err=%v", globexRecords, err)
	}
}

func TestTenantUpdateInvalidatesOnlyThatTenantScope(t *testing.T) {
	service, _ := newTestService(t)
	acme, err := service.BuildReview(ReviewRequest{TenantID: "acme"})
	if err != nil {
		t.Fatalf("build acme review: %v", err)
	}
	if _, err := service.BuildReview(ReviewRequest{TenantID: "globex"}); err != nil {
		t.Fatalf("build globex review: %v", err)
	}

	version := "1.5.0"
	features := map[string]bool{"beta_reports": false, "sso": true}
	if _, err := service.UpdateTenant("globex", TenantPatch{Version: &version, Features: &features}); err != nil {
		t.Fatalf("update globex: %v", err)
	}

	acmeNext, err := service.BuildReview(ReviewRequest{TenantID: "acme"})
	if err != nil {
		t.Fatalf("rebuild acme review: %v", err)
	}
	if !acmeNext.CacheHit || len(acmeNext.Items) != len(acme.Items) {
		t.Fatalf("acme scope was unnecessarily invalidated: cache_hit=%v", acmeNext.CacheHit)
	}
	globexNext, err := service.BuildReview(ReviewRequest{TenantID: "globex"})
	if err != nil {
		t.Fatalf("rebuild globex review: %v", err)
	}
	if globexNext.CacheHit {
		t.Fatalf("globex scope cache should have been invalidated")
	}
	if globexNext.Version != version {
		t.Fatalf("globex version = %q, want %q", globexNext.Version, version)
	}

	found := false
	for _, info := range service.CacheInfo() {
		switch info.TenantID {
		case "acme":
			found = info.Cached
		}
	}
	if !found {
		t.Fatalf("acme cache should remain populated")
	}
}

func TestRetractionInvalidatesOnlyTenantScope(t *testing.T) {
	service, _ := newTestService(t)
	acme, err := service.BuildReview(ReviewRequest{TenantID: "acme"})
	if err != nil {
		t.Fatalf("build acme review: %v", err)
	}
	if _, err := service.BuildReview(ReviewRequest{TenantID: "globex"}); err != nil {
		t.Fatalf("build globex review: %v", err)
	}
	snapshot, err := service.SendReview(acme.ID)
	if err != nil {
		t.Fatalf("send acme review: %v", err)
	}
	if _, err := service.Retract(RetractionRequest{
		TenantID:   "acme",
		SnapshotID: snapshot.ID,
		EntryIDs:   []string{"diff-0001"},
	}); err != nil {
		t.Fatalf("retract acme: %v", err)
	}
	globexNext, err := service.BuildReview(ReviewRequest{TenantID: "globex"})
	if err != nil {
		t.Fatalf("rebuild globex review: %v", err)
	}
	if !globexNext.CacheHit {
		t.Fatalf("globex cache should not be invalidated by acme retraction")
	}
}

func TestPersistedStateRoundTripsSnapshotsAndRetractionDiffs(t *testing.T) {
	service, store := newTestService(t)
	review, err := service.BuildReview(ReviewRequest{TenantID: "acme"})
	if err != nil {
		t.Fatalf("build review: %v", err)
	}
	snapshot, err := service.SendReview(review.ID)
	if err != nil {
		t.Fatalf("send review: %v", err)
	}
	if _, err := service.Retract(RetractionRequest{
		TenantID:   "acme",
		SnapshotID: snapshot.ID,
		EntryIDs:   []string{"diff-0002"},
	}); err != nil {
		t.Fatalf("retract: %v", err)
	}

	reloaded, err := NewService(
		MockCatalog(time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)),
		store.State,
		nil,
	)
	if err != nil {
		t.Fatalf("reload service: %v", err)
	}
	reloadedSnapshot, err := reloaded.GetSnapshot(snapshot.ID)
	if err != nil {
		t.Fatalf("reload snapshot: %v", err)
	}
	if reloadedSnapshot.Digest != snapshot.Digest || len(reloadedSnapshot.Items) != len(snapshot.Items) {
		t.Fatalf("snapshot did not survive state round trip")
	}
	records, err := reloaded.ListRetractions("acme")
	if err != nil || len(records) != 1 {
		t.Fatalf("reloaded retractions = %v, err=%v", records, err)
	}
	if records[0].Diff.Removed[0].Entry.ID != "diff-0002" {
		t.Fatalf("retraction removed diff was not preserved")
	}
}

func TestFileStoreRoundTrip(t *testing.T) {
	service, _ := newTestService(t)
	path := filepath.Join(t.TempDir(), "nested", "state.json")
	fileStore := &FileStore{Path: path}
	if _, err := service.BuildReview(ReviewRequest{TenantID: "acme"}); err != nil {
		t.Fatalf("build review: %v", err)
	}
	if err := fileStore.Save(service.state); err != nil {
		t.Fatalf("save file: %v", err)
	}
	loaded, err := LoadFile(path)
	if err != nil {
		t.Fatalf("load file: %v", err)
	}
	if len(loaded.Reviews) != 1 || len(loaded.Tenants) != 3 {
		t.Fatalf("loaded state reviews=%d tenants=%d", len(loaded.Reviews), len(loaded.Tenants))
	}
}
