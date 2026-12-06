package licensing

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func setup(t *testing.T) (*Service, *Store, string) {
	t.Helper()
	auditPath := filepath.Join(t.TempDir(), "audit.json")
	st := NewStore(auditPath)
	mock := NewRegionMock()
	st.AddAsset(&Asset{ID: "img-1", Kind: AssetImage, Name: "banner", LicenseID: "LIC-A"})
	st.AddDerived(&DerivedContent{
		ID: "der-eu", AssetID: "img-1", Purpose: "marketing", Region: "EU",
		Version: 1, Status: "ready", Permissions: []string{"read", "export"},
		Lease: &Lease{ID: "lease-1", Holder: "eu", ExpiresAt: time.Now().Add(time.Hour)},
	})
	st.AddDerived(&DerivedContent{
		ID: "der-us", AssetID: "img-1", Purpose: "marketing", Region: "US",
		Version: 2, Status: "processing", Permissions: []string{"read"},
		Lease: &Lease{ID: "lease-2", Holder: "us", ExpiresAt: time.Now().Add(time.Hour)},
	})
	mock.Restrict("LIC-X", "EU")
	return NewService(st, mock), st, auditPath
}

func TestImpactListedFirst(t *testing.T) {
	svc, _, _ := setup(t)
	cr, err := svc.RequestChange("img-1", "LIC-X")
	if err != nil {
		t.Fatal(err)
	}
	if cr.Stage != StageImpactListed {
		t.Fatalf("stage = %s", cr.Stage)
	}
	if len(cr.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(cr.Items))
	}
	if cr.OldLicense != "LIC-A" || cr.NewLicense != "LIC-X" {
		t.Fatalf("licenses = %s -> %s", cr.OldLicense, cr.NewLicense)
	}
}

func TestRegionConflictPreservesDerivedState(t *testing.T) {
	svc, st, _ := setup(t)
	cr, err := svc.RequestChange("img-1", "LIC-X")
	if err != nil {
		t.Fatal(err)
	}
	var eu *AffectedItem
	for i := range cr.Items {
		if cr.Items[i].DerivedID == "der-eu" {
			eu = &cr.Items[i]
		}
	}
	if eu == nil || eu.State != ItemConflict || eu.Conflict == "" {
		t.Fatalf("expected region conflict, got %+v", eu)
	}
	d, _ := st.Derived("der-eu")
	if d.Lease == nil || d.Lease.ID != "lease-1" {
		t.Fatal("lease lost")
	}
	if d.Status != "ready" || len(d.Permissions) != 2 {
		t.Fatalf("status/permissions changed: %+v", d)
	}
}

func TestNoNewVersionBeforeReapproval(t *testing.T) {
	svc, st, _ := setup(t)
	cr, _ := svc.RequestChange("img-1", "LIC-Y")
	if _, err := svc.Finalize(cr.ID); err != ErrStageOrder {
		t.Fatalf("finalize before approval: %v", err)
	}
	if _, err := svc.BeginItemReview(cr.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Finalize(cr.ID); err != ErrStageOrder {
		t.Fatalf("finalize during review: %v", err)
	}
	d, _ := st.Derived("der-us")
	if d.Version != 2 {
		t.Fatalf("version bumped to %d before approval", d.Version)
	}
}

func TestStagedApprovalAndReplacement(t *testing.T) {
	svc, st, _ := setup(t)
	cr, _ := svc.RequestChange("img-1", "LIC-Y")
	if _, err := svc.ApproveItem(cr.ID, "der-us"); err != ErrStageOrder {
		t.Fatalf("approve before review stage: %v", err)
	}
	if _, err := svc.BeginItemReview(cr.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RequestReplacement(cr.ID, "der-eu"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApproveChange(cr.ID); err != ErrPendingItems {
		t.Fatalf("approve with pending items: %v", err)
	}
	if _, err := svc.ApproveItem(cr.ID, "der-eu"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApproveItem(cr.ID, "der-us"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApproveChange(cr.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Finalize(cr.ID); err != nil {
		t.Fatal(err)
	}
	asset, _ := st.Asset("img-1")
	if asset.LicenseID != "LIC-Y" {
		t.Fatalf("license = %s", asset.LicenseID)
	}
	d, _ := st.Derived("der-eu")
	if d.Version != 2 {
		t.Fatalf("der-eu version = %d, want 2", d.Version)
	}
}

func TestConflictItemCannotBeApproved(t *testing.T) {
	svc, _, _ := setup(t)
	cr, _ := svc.RequestChange("img-1", "LIC-X")
	if _, err := svc.BeginItemReview(cr.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApproveItem(cr.ID, "der-eu"); err == nil {
		t.Fatal("expected conflict error")
	}
}

func TestAuditRetainsOldValues(t *testing.T) {
	svc, _, auditPath := setup(t)
	cr, _ := svc.RequestChange("img-1", "LIC-Y")
	_, _ = svc.BeginItemReview(cr.ID)
	_, _ = svc.RequestReplacement(cr.ID, "der-eu")
	_, _ = svc.ApproveItem(cr.ID, "der-eu")
	_, _ = svc.ApproveItem(cr.ID, "der-us")
	_, _ = svc.ApproveChange(cr.ID)
	_, _ = svc.Finalize(cr.ID)

	data, err := os.ReadFile(auditPath)
	if err != nil {
		t.Fatal(err)
	}
	var sawOld, sawSeq bool
	for i, line := range splitLines(data) {
		var rec AuditRecord
		if err := json.Unmarshal(line, &rec); err != nil {
			t.Fatal(err)
		}
		if rec.Seq != i+1 {
			t.Fatalf("seq = %d at line %d", rec.Seq, i)
		}
		sawSeq = true
		if rec.OldLicense == "LIC-A" && rec.OldPurpose == "marketing" {
			sawOld = true
		}
	}
	if !sawSeq || !sawOld {
		t.Fatalf("audit missing old values: %s", data)
	}
}

func TestHistoricalExportKeepsOriginalPurpose(t *testing.T) {
	svc, st, _ := setup(t)
	exp, err := svc.Export("der-us")
	if err != nil {
		t.Fatal(err)
	}
	if exp.PurposeID != "marketing" || exp.Version != 2 {
		t.Fatalf("export = %+v", exp)
	}
	// Change purpose after export; historical record must keep the old id.
	d, _ := st.Derived("der-us")
	d.Purpose = "editorial"
	got := st.Exports()[0]
	if got.PurposeID != "marketing" {
		t.Fatalf("historical purpose rewritten to %s", got.PurposeID)
	}
}

func splitLines(b []byte) [][]byte {
	var out [][]byte
	start := 0
	for i, c := range b {
		if c == '\n' {
			out = append(out, b[start:i])
			start = i + 1
		}
	}
	return out
}
