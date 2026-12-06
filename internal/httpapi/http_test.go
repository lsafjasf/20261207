package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"code-routing/internal/domain"
	"code-routing/internal/mockdata"
	"code-routing/internal/routing"
	"code-routing/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *routing.Service) {
	t.Helper()
	corpus, err := mockdata.Load(filepath.Join("..", "..", "mock"))
	if err != nil {
		t.Fatalf("load corpus: %v", err)
	}
	st := store.New(t.TempDir())
	svc, err := routing.New(st, corpus,
		domain.NewFakeClock(time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)))
	if err != nil {
		t.Fatalf("service: %v", err)
	}
	srv := New(svc, st, nil)
	return httptest.NewServer(srv.Handler()), svc
}

func doJSON(t *testing.T, method, url string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode: %v", err)
		}
	}
	req, err := http.NewRequest(method, url, &buf)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	var decoded map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return resp.StatusCode, decoded
}

func TestHealthAndOverview(t *testing.T) {
	srv, _ := newTestServer(t)
	defer srv.Close()

	status, body := doJSON(t, http.MethodGet, srv.URL+"/healthz", nil)
	if status != http.StatusOK || body["status"] != "ok" {
		t.Fatalf("health = %d %v", status, body)
	}
	status, body = doJSON(t, http.MethodGet, srv.URL+"/api/v1/overview", nil)
	if status != http.StatusOK {
		t.Fatalf("overview status = %d", status)
	}
	if _, ok := body["json_files"]; !ok {
		t.Fatal("overview must list JSON file paths")
	}
}

func TestQueryAndCoverageHTTP(t *testing.T) {
	srv, _ := newTestServer(t)
	defer srv.Close()

	status, body := doJSON(t, http.MethodPost, srv.URL+"/api/v1/queries",
		map[string]string{"question_id": "q-04"})
	if status != http.StatusCreated {
		t.Fatalf("query status = %d body=%v", status, body)
	}
	coverage, ok := body["coverage"].(map[string]any)
	if !ok {
		t.Fatal("coverage block missing")
	}
	if coverage["fully_covered"] != false {
		t.Fatalf("coverage = %v, want fully_covered=false", coverage)
	}
	gaps, ok := body["gaps"].([]any)
	if !ok || len(gaps) == 0 {
		t.Fatal("gaps must be retained in the response")
	}
}

func TestRevokeFlowHTTP(t *testing.T) {
	srv, _ := newTestServer(t)
	defer srv.Close()

	if _, body := doJSON(t, http.MethodPost, srv.URL+"/api/v1/queries",
		map[string]string{"question_id": "q-01"}); body == nil {
		t.Fatal("seed query failed")
	}

	status, body := doJSON(t, http.MethodPost,
		srv.URL+"/api/v1/repositories/repo-checkout-go/revoke",
		map[string]string{"reason": "http test"})
	if status != http.StatusOK {
		t.Fatalf("revoke status = %d body=%v", status, body)
	}
	deleted, _ := body["deleted_fragments"].([]any)
	if len(deleted) != 2 {
		t.Fatalf("deleted fragments = %v", deleted)
	}

	status, reconcile := doJSON(t, http.MethodGet,
		srv.URL+"/api/v1/reconcile", nil)
	if status != http.StatusOK || reconcile["healthy"] != true {
		t.Fatalf("reconcile = %d %v", status, reconcile)
	}

	status, errBody := doJSON(t, http.MethodPost,
		srv.URL+"/api/v1/repositories/does-not-exist/revoke",
		map[string]string{})
	if status != http.StatusNotFound || errBody["error"] != "not_found" {
		t.Fatalf("expected 404, got %d %v", status, errBody)
	}
}

func TestLeaseHTTP(t *testing.T) {
	srv, _ := newTestServer(t)
	defer srv.Close()

	status, body := doJSON(t, http.MethodPost, srv.URL+"/api/v1/leases",
		map[string]any{
			"fragment_id": "frag-rs-notify-01",
			"holder":      "auditor",
			"ttl_seconds": 300,
		})
	if status != http.StatusCreated {
		t.Fatalf("lease status = %d body=%v", status, body)
	}
	leaseID, _ := body["id"].(string)

	status, body = doJSON(t, http.MethodPost,
		srv.URL+"/api/v1/leases/"+leaseID+"/release",
		map[string]string{"holder": "wrong"})
	if status != http.StatusBadRequest {
		t.Fatalf("wrong-holder release status = %d", status)
	}

	status, _ = doJSON(t, http.MethodPost,
		srv.URL+"/api/v1/leases/"+leaseID+"/release",
		map[string]string{"holder": "auditor"})
	if status != http.StatusOK {
		t.Fatalf("release status = %d", status)
	}
}
