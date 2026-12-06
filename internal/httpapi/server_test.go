package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"datasetreview/internal/mockbbox"
	"datasetreview/internal/review"
	"datasetreview/internal/store"
)

const httpSamples = `{
  "samples": [
    {"id":"img-0001","category":"vehicle","source":"openimages","annotationVersion":"v3","license":"CC-BY-4.0","contentHash":"h1","status":"disputed","label":"car","createdAt":"2026-11-01T00:00:00Z","updatedAt":"2026-11-01T00:00:00Z"}
  ]
}`

func newTestServer(t *testing.T) (http.Handler, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "samples.json"), httpSamples)
	mustWrite(t, filepath.Join(dir, "coverage_targets.json"), `{"targets":[]}`)
	mustWrite(t, filepath.Join(dir, "mock_bboxes.json"), `{"bboxes":[]}`)

	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	svc := review.New(st, mockbbox.New(st))
	return New(svc).Handler(), st
}

func mustWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func do(t *testing.T, h http.Handler, method, target, body string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != "" {
		reader = bytes.NewReader([]byte(body))
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, target, reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	parsed := map[string]any{}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
			t.Fatalf("response not JSON (%d): %s", rec.Code, rec.Body.String())
		}
	}
	return rec, parsed
}

func TestArbitrateThenTrainingExclusionFlow(t *testing.T) {
	h, _ := newTestServer(t)

	rec, _ := do(t, h, http.MethodPost, "/api/v1/samples/img-0001/arbitrate",
		`{"arbitrator":"reviewer-chen","decision":"quarantine","reason":"bad label"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("arbitrate status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec, body := do(t, h, http.MethodGet, "/api/v1/training/export", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("export status=%d", rec.Code)
	}
	entries, ok := body["entries"].([]any)
	if !ok || len(entries) != 0 {
		t.Fatalf("quarantined image must not appear in training export: %v", body["entries"])
	}

	rec, body = do(t, h, http.MethodGet, "/api/v1/quarantine", "")
	q := body["quarantine"].([]any)
	first := q[0].(map[string]any)
	if first["arbitrator"] != "reviewer-chen" {
		t.Fatalf("arbitrator missing from quarantine view: %v", first)
	}
}

func TestArbitrateValidationStatusCodes(t *testing.T) {
	h, _ := newTestServer(t)

	rec, _ := do(t, h, http.MethodPost, "/api/v1/samples/img-0001/arbitrate",
		`{"decision":"uphold"}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing arbitrator: status=%d want 422", rec.Code)
	}

	rec, _ = do(t, h, http.MethodPost, "/api/v1/samples/unknown/arbitrate",
		`{"arbitrator":"a","decision":"uphold"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown sample: status=%d want 404", rec.Code)
	}

	// After quarantine the image leaves the dispute queue.
	rec, _ = do(t, h, http.MethodPost, "/api/v1/samples/img-0001/arbitrate",
		`{"arbitrator":"reviewer-chen","decision":"quarantine","reason":"x"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("quarantine: status=%d", rec.Code)
	}
	_, body := do(t, h, http.MethodGet, "/api/v1/disputes", "")
	if len(body["disputes"].([]any)) != 0 {
		t.Fatal("quarantined image must leave the reviewable dispute queue")
	}
}
