package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"reviewbatch/internal/domain"
	"reviewbatch/internal/graph"
	"reviewbatch/internal/mock"
	"reviewbatch/internal/store"
)

func newTestServer(t *testing.T, failCommit int) (*Server, *graph.Service) {
	t.Helper()
	ar, err := store.New(filepath.Join(t.TempDir(), "archive"))
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	mp := mock.NewProvider()
	var merger graph.MergeFunc
	if failCommit > 0 {
		merger = func(_ int, node *domain.CommitNode) error {
			if node.ID == failCommit {
				return errors.New("simulated conflict")
			}
			return nil
		}
	}
	svc, err := graph.New(ar, mp, merger)
	if err != nil {
		t.Fatalf("graph: %v", err)
	}
	return NewServer(svc), svc
}

func do(t *testing.T, h http.Handler, method, path string, body any) (int, any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode response %q: %v", rec.Body.String(), err)
		}
	}
	return rec.Code, out
}

func asMap(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("expected object, got %T: %v", v, v)
	}
	return m
}

func TestEndToEndVersionedAPI(t *testing.T) {
	server, _ := newTestServer(t, 0)
	h := server.Handler()

	status, raw := do(t, h, "GET", "/api/v1/health", nil)
	if status != http.StatusOK || asMap(t, raw)["api"] != "v1" {
		t.Fatalf("health failed: %d %v", status, raw)
	}

	mockCommits := []map[string]any{
		{"sha": "a1", "title": "Add API", "files": []string{"api.go"}, "interface": "billing", "version": "v2"},
		{"sha": "a2", "title": "Extend API", "parent_shas": []string{"a1"}, "files": []string{"api.go", "handler.go"}, "interface": "billing", "version": "v2"},
		{"sha": "b1", "title": "Metrics", "files": []string{"metrics.go"}, "interface": "billing", "version": "v2"},
	}
	for _, mc := range mockCommits {
		if status, body := do(t, h, "POST", "/api/v1/mock/commits", mc); status != http.StatusCreated {
			t.Fatalf("seed mock %v: %d %v", mc["sha"], status, body)
		}
		if status, body := do(t, h, "POST", "/api/v1/commits", map[string]string{"sha": mc["sha"].(string)}); status != http.StatusCreated {
			t.Fatalf("register %v: %d %v", mc["sha"], status, body)
		}
	}

	status, raw = do(t, h, "POST", "/api/v1/reviews/plan", nil)
	if status != http.StatusOK {
		t.Fatalf("plan: %d %v", status, raw)
	}
	reviews := raw.([]any)
	if len(reviews) != 2 {
		t.Fatalf("expected 2 reviews (overlapping chain + disjoint), got %d", len(reviews))
	}

	status, raw = do(t, h, "POST", "/api/v1/batches", map[string]string{"interface": "billing", "version": "v2"})
	if status != http.StatusCreated {
		t.Fatalf("create batch: %d %v", status, raw)
	}
	body := asMap(t, raw)
	batchNo := int(body["number"].(float64))

	status, raw = do(t, h, "POST", "/api/v1/batches/1/merge", map[string]string{"source": "ci"})
	if status != http.StatusOK || asMap(t, raw)["status"] != string(domain.BatchCompleted) {
		t.Fatalf("merge: %d %v", status, raw)
	}
	if batchNo != 1 {
		t.Fatalf("batch number not preserved: %d", batchNo)
	}
}

func TestAPIMergeFailureKeepsBatchNumber(t *testing.T) {
	server, svc := newTestServer(t, 2)
	h := server.Handler()

	for _, mc := range []map[string]any{
		{"sha": "a1", "title": "Add API", "files": []string{"api.go"}, "interface": "billing", "version": "v2"},
		{"sha": "b1", "title": "Metrics", "files": []string{"metrics.go"}, "interface": "billing", "version": "v2"},
	} {
		do(t, h, "POST", "/api/v1/mock/commits", mc)
		do(t, h, "POST", "/api/v1/commits", map[string]string{"sha": mc["sha"].(string)})
	}
	do(t, h, "POST", "/api/v1/reviews/plan", nil)
	do(t, h, "POST", "/api/v1/batches", map[string]string{"interface": "billing", "version": "v2"})

	status, body := do(t, h, "POST", "/api/v1/batches/1/merge", nil)
	if status != http.StatusConflict {
		t.Fatalf("expected conflict, got %d", status)
	}
	batch := asMap(t, body)["batch"].(map[string]any)
	if batch["status"] != string(domain.BatchFailed) || batch["number"].(float64) != 1 {
		t.Fatalf("failed batch lost its number/state: %v", batch)
	}

	status, body = do(t, h, "GET", "/api/v1/archive/rollbacks", nil)
	if status != http.StatusOK {
		t.Fatalf("rollbacks: %d", status)
	}
	if len(body.([]any)) != 1 {
		t.Fatalf("expected one archived rollback point: %v", body)
	}

	// The failed commit stays active, batch #1 still exists for a retry.
	if svc.State().Commits[2].Status != domain.StatusActive {
		t.Fatalf("failed commit not rolled back: %v", svc.State().Commits[2].Status)
	}
	if _, err := svc.Batch(1); err != nil {
		t.Fatalf("batch number not retained: %v", err)
	}
}

func TestAPIWithdrawalCascade(t *testing.T) {
	server, svc := newTestServer(t, 0)
	h := server.Handler()

	do(t, h, "POST", "/api/v1/mock/commits", map[string]any{"sha": "a1", "title": "Add API", "files": []string{"api.go"}, "interface": "billing", "version": "v2"})
	do(t, h, "POST", "/api/v1/mock/commits", map[string]any{"sha": "a2", "title": "Extend", "parent_shas": []string{"a1"}, "files": []string{"handler.go"}, "interface": "billing", "version": "v2"})
	do(t, h, "POST", "/api/v1/commits", map[string]string{"sha": "a1"})
	do(t, h, "POST", "/api/v1/commits", map[string]string{"sha": "a2"})
	do(t, h, "POST", "/api/v1/reviews/plan", nil)

	status, _ := do(t, h, "POST", "/api/v1/commits/1/withdraw", map[string]string{"source": "operator"})
	if status != http.StatusOK {
		t.Fatalf("withdraw status %d", status)
	}
	if svc.State().Commits[2].Status != domain.StatusInvalidated {
		t.Fatalf("successor not invalidated via API: %v", svc.State().Commits[2].Status)
	}

	status, body := do(t, h, "POST", "/api/v1/batches", map[string]string{"interface": "billing", "version": "v2"})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("blocked review must reject batch creation, got %d %v", status, body)
	}
}
