package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"licensing/internal/licensing"
)

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	auditPath := os.Getenv("AUDIT_FILE")
	if auditPath == "" {
		auditPath = "data/audit.json"
	}

	store := licensing.NewStore(auditPath)
	mock := licensing.NewRegionMock()
	seed(store, mock)

	svc := licensing.NewService(store, mock)
	log.Printf("licensing service listening on %s, audit file %s", addr, auditPath)
	log.Fatal(http.ListenAndServe(addr, licensing.NewHandler(svc, store)))
}

func seed(store *licensing.Store, mock *licensing.RegionMock) {
	store.AddAsset(&licensing.Asset{
		ID: "img-1", Kind: licensing.AssetImage, Name: "hero-banner", LicenseID: "LIC-A",
		Grants: []licensing.LicenseGrant{
			{LicenseID: "LIC-A", Purpose: "marketing", Region: "EU", Allowed: true},
			{LicenseID: "LIC-A", Purpose: "marketing", Region: "US", Allowed: true},
		},
	})
	store.AddAsset(&licensing.Asset{
		ID: "aud-1", Kind: licensing.AssetAudio, Name: "intro-jingle", LicenseID: "LIC-B",
		Grants: []licensing.LicenseGrant{
			{LicenseID: "LIC-B", Purpose: "broadcast", Region: "EU", Allowed: true},
		},
	})
	store.AddAsset(&licensing.Asset{
		ID: "doc-1", Kind: licensing.AssetDocument, Name: "press-kit", LicenseID: "LIC-C",
		Grants: []licensing.LicenseGrant{
			{LicenseID: "LIC-C", Purpose: "editorial", Region: "US", Allowed: true},
		},
	})
	store.AddDerived(&licensing.DerivedContent{
		ID: "der-1", AssetID: "img-1", Purpose: "marketing", Region: "EU",
		Version: 1, Status: "ready", Permissions: []string{"read", "export"},
		Lease: &licensing.Lease{ID: "lease-1", Holder: "campaign-eu", ExpiresAt: time.Now().Add(30 * 24 * time.Hour).UTC()},
	})
	store.AddDerived(&licensing.DerivedContent{
		ID: "der-2", AssetID: "img-1", Purpose: "marketing", Region: "US",
		Version: 3, Status: "processing", Permissions: []string{"read"},
		Lease: &licensing.Lease{ID: "lease-2", Holder: "campaign-us", ExpiresAt: time.Now().Add(7 * 24 * time.Hour).UTC()},
	})
	// Local mock: LIC-X is restricted in the EU, so moving img-1 to LIC-X
	// flags der-1 as a region conflict without touching its lease/status.
	mock.Restrict("LIC-X", "EU")
}
