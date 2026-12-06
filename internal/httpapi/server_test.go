package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"ownershipsvc/internal/ownership"
)

func newTestServer(t *testing.T) (*httptest.Server, *mutableTestClock) {
	t.Helper()
	mockDir := t.TempDir()
	dataDir := t.TempDir()
	must := func(name, content string) {
		if err := os.WriteFile(filepath.Join(mockDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	must("contributions.json", `[
		{"path":"svc/api","user":"alice","commits":20,"lastCommitAt":"2026-11-01T09:00:00Z"},
		{"path":"svc/api","user":"bob","commits":15,"lastCommitAt":"2026-08-01T09:00:00Z"}
	]`)
	must("roles.json", `[
		{"user":"alice","role":"tech_lead","effectiveFrom":"2026-01-01T00:00:00Z","version":1},
		{"user":"bob","role":"maintainer","effectiveFrom":"2026-01-01T00:00:00Z","version":1}
	]`)
	must("verification.json", `[]`)
	clock := &mutableTestClock{t: time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)}
	svc := ownership.NewService(mockDir, dataDir, clock)
	return httptest.NewServer(New(svc).Handler()), clock
}

type mutableTestClock struct{ t time.Time }

func (c *mutableTestClock) Now() time.Time { return c.t }

func doJSON(t *testing.T, method, url string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req, err := http.NewRequest(method, url, &buf)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, out
}

func TestHTTP_FullFlow(t *testing.T) {
	srv, _ := newTestServer(t)
	defer srv.Close()

	status, body := doJSON(t, "GET", srv.URL+"/v1/candidates?path=svc/api", nil)
	if status != http.StatusOK {
		t.Fatalf("candidates status=%d body=%v", status, body)
	}
	cands := body["candidates"].([]any)
	if len(cands) == 0 {
		t.Fatal("no candidates returned")
	}

	status, body = doJSON(t, "POST", srv.URL+"/v1/overrides", map[string]any{
		"path": "svc/api", "user": "bob", "reviewer": "lead", "reason": "x", "ttlHours": 1,
	})
	if status != http.StatusCreated {
		t.Fatalf("override status=%d body=%v", status, body)
	}

	status, body = doJSON(t, "GET", srv.URL+"/v1/owners?path=svc/api", nil)
	if status != http.StatusOK || body["source"] != "override" {
		t.Fatalf("owner body=%v status=%d", body, status)
	}

	status, body = doJSON(t, "GET", srv.URL+"/v1/overrides", nil)
	if status != http.StatusOK || body["version"].(float64) != 1 {
		t.Fatalf("list overrides body=%v", body)
	}

	status, body = doJSON(t, "POST", srv.URL+"/v1/overrides/review", map[string]any{
		"path": "svc/api", "status": "reject", "note": "no",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("reviewing an active override should fail until recompute, got %d %v", status, body)
	}
}

func TestHTTP_HealthAndBadRequest(t *testing.T) {
	srv, _ := newTestServer(t)
	defer srv.Close()
	status, body := doJSON(t, "GET", srv.URL+"/healthz", nil)
	if status != http.StatusOK || body["status"] != "ok" {
		t.Fatalf("health = %d %v", status, body)
	}
	status, _ = doJSON(t, "GET", srv.URL+"/v1/candidates", nil)
	if status != http.StatusBadRequest {
		t.Fatalf("missing path should be 400, got %d", status)
	}
}
