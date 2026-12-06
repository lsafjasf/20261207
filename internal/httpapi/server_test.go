package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"interest-consent/internal/interest"
)

func newTestServer(t *testing.T) (*httptest.Server, *interest.Service) {
	t.Helper()
	store, err := interest.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, err := interest.NewService(store, interest.SystemClock{})
	if err != nil {
		t.Fatal(err)
	}
	return httptest.NewServer(New(svc).Routes()), svc
}

func doJSON(t *testing.T, method, url string, body any) (int, any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, url, &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return resp.StatusCode, out
}

func asMap(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("expected object, got %T: %v", v, v)
	}
	return m
}

func asSlice(t *testing.T, v any) []any {
	t.Helper()
	s, ok := v.([]any)
	if !ok {
		t.Fatalf("expected array, got %T: %v", v, v)
	}
	return s
}

func firstItemID(t *testing.T, base string) string {
	t.Helper()
	status, body := doJSON(t, http.MethodPost, base+"/api/users/u1/infer",
		map[string]int{"round": 1, "limit": 1})
	if status != http.StatusOK {
		t.Fatalf("infer status %d: %v", status, body)
	}
	items := asMap(t, body)["items"].([]any)
	return items[0].(map[string]any)["id"].(string)
}

func TestFullConsentLifecycleOverHTTP(t *testing.T) {
	srv, _ := newTestServer(t)
	defer srv.Close()
	base := srv.URL

	itemID := firstItemID(t, base)

	// Inferred tag is absent from the personalization context.
	status, ctx := doJSON(t, http.MethodGet, base+"/api/users/u1/context", nil)
	if status != http.StatusOK || len(asSlice(t, asMap(t, ctx)["tags"])) != 0 {
		t.Fatalf("unauthorized context leak: %d %v", status, ctx)
	}

	// Enabling without prior authorization is a 409 phase conflict.
	status, raw := doJSON(t, http.MethodPost, base+"/api/items/"+itemID+"/enable",
		map[string]string{"userId": "u1"})
	if status != http.StatusConflict {
		t.Fatalf("want 409, got %d: %v", status, raw)
	}

	// Explicit authorization with a stated purpose.
	status, raw = doJSON(t, http.MethodPost, base+"/api/items/"+itemID+"/authorize",
		map[string]string{"userId": "u1", "purpose": "feed-personalization"})
	body := asMap(t, raw)
	if status != http.StatusOK || body["phase"] != "authorized" {
		t.Fatalf("authorize failed: %d %v", status, raw)
	}

	// Staged enablement, then the tag finally enters the context.
	status, _ = doJSON(t, http.MethodPost, base+"/api/items/"+itemID+"/enable",
		map[string]string{"userId": "u1"})
	if status != http.StatusOK {
		t.Fatalf("enable failed: %d", status)
	}
	status, ctxRaw := doJSON(t, http.MethodGet, base+"/api/users/u1/context", nil)
	ctx = ctxRaw
	if status != http.StatusOK || len(asSlice(t, asMap(t, ctx)["tags"])) != 1 {
		t.Fatalf("enabled tag missing from context: %v", ctx)
	}

	// Revocation removes it immediately and bumps the cache version.
	versionBefore := int(asMap(t, ctx)["cacheVersion"].(float64))
	status, raw = doJSON(t, http.MethodPost, base+"/api/items/"+itemID+"/revoke",
		map[string]string{"userId": "u1", "reason": "user-withdrawal"})
	body = asMap(t, raw)
	if status != http.StatusOK || body["phase"] != "revoked" {
		t.Fatalf("revoke failed: %d %v", status, raw)
	}
	status, ctx = doJSON(t, http.MethodGet, base+"/api/users/u1/context", nil)
	if status != http.StatusOK || len(asSlice(t, asMap(t, ctx)["tags"])) != 0 {
		t.Fatalf("revoked tag leaked: %v", ctx)
	}
	if int(asMap(t, ctx)["cacheVersion"].(float64)) <= versionBefore {
		t.Fatal("cache version did not advance after revocation")
	}

	// Reconciliation is healthy and history retains the old phase.
	status, reportRaw := doJSON(t, http.MethodGet, base+"/api/reconcile", nil)
	report := asMap(t, reportRaw)
	if status != http.StatusOK || report["healthy"] != true {
		t.Fatalf("unhealthy reconciliation: %v", reportRaw)
	}
	status, historyRaw := doJSON(t, http.MethodGet,
		base+"/api/items/"+itemID+"/history?userId=u1", nil)
	if status != http.StatusOK {
		t.Fatalf("history failed: %d", status)
	}
	snaps := asSlice(t, historyRaw)
	first := asMap(t, snaps[0])
	if first["oldPhase"] != "inferred" || first["newPhase"] != "authorized" {
		t.Fatalf("snapshot did not retain old value: %v", first)
	}
}

func TestLeaseFlowAndCrossUserRejection(t *testing.T) {
	srv, _ := newTestServer(t)
	defer srv.Close()
	base := srv.URL
	itemID := firstItemID(t, base)

	// Lease before enablement is rejected with 409.
	status, raw := doJSON(t, http.MethodPost, base+"/api/items/"+itemID+"/leases",
		map[string]any{"userId": "u1", "resource": "rec-bundle", "ttlSeconds": 60})
	if status != http.StatusConflict {
		t.Fatalf("want 409 for unauthorized lease, got %d: %v", status, raw)
	}

	doJSON(t, http.MethodPost, base+"/api/items/"+itemID+"/authorize",
		map[string]string{"userId": "u1", "purpose": "feed"})
	doJSON(t, http.MethodPost, base+"/api/items/"+itemID+"/enable",
		map[string]string{"userId": "u1"})

	status, leaseRaw := doJSON(t, http.MethodPost, base+"/api/items/"+itemID+"/leases",
		map[string]any{"userId": "u1", "resource": "rec-bundle", "ttlSeconds": 60})
	if status != http.StatusCreated {
		t.Fatalf("lease create failed: %d %v", status, leaseRaw)
	}
	leaseID := asMap(t, leaseRaw)["id"].(string)

	status, leasesRaw := doJSON(t, http.MethodGet, base+"/api/users/u1/leases", nil)
	if status != http.StatusOK || len(asSlice(t, leasesRaw)) != 1 {
		t.Fatalf("active lease missing: %d %v", status, leasesRaw)
	}

	// Another user cannot release the lease.
	status, raw = doJSON(t, http.MethodPost, base+"/api/leases/"+leaseID+"/release",
		map[string]string{"userId": "intruder", "reason": "attempt"})
	if status != http.StatusForbidden {
		t.Fatalf("want 403, got %d: %v", status, raw)
	}

	// The owner releases it normally.
	status, raw = doJSON(t, http.MethodPost, base+"/api/leases/"+leaseID+"/release",
		map[string]string{"userId": "u1", "reason": "done"})
	rel := asMap(t, raw)
	if status != http.StatusOK || rel["released"] != true {
		t.Fatalf("release failed: %d %v", status, raw)
	}
}

func TestUnknownItemAndMalformedBody(t *testing.T) {
	srv, _ := newTestServer(t)
	defer srv.Close()
	base := srv.URL

	status, _ := doJSON(t, http.MethodPost, base+"/api/items/tag-999999/revoke",
		map[string]string{"userId": "u1"})
	if status != http.StatusNotFound {
		t.Fatalf("want 404, got %d", status)
	}

	// Empty body must not be silently accepted.
	req, _ := http.NewRequest(http.MethodPost,
		base+"/api/items/tag-000001/authorize", bytes.NewReader(nil))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("want 400 for empty body, got %d", resp.StatusCode)
	}
}
