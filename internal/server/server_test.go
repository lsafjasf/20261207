package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"visualhintwatch/internal/workflow"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	result := workflow.RunDemo()
	return New(result.Store, &result.Report)
}

func do(t *testing.T, h http.Handler, method, path, role, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if role != "" {
		req.Header.Set("X-Role", role)
	}
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestChangesRequiresKnownRole(t *testing.T) {
	srv := newTestServer(t)

	rec := do(t, srv.Mux, http.MethodGet, "/api/changes", "viewer", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("viewer GET changes status = %d", rec.Code)
	}

	var payload struct {
		Changes []struct {
			RegionID   string `json:"regionId"`
			HintStatus string `json:"hintStatus"`
		} `json:"changes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode changes: %v", err)
	}
	if len(payload.Changes) != 6 {
		t.Fatalf("changes length = %d, want 6", len(payload.Changes))
	}
}

func TestRBACDeniesViewerMutation(t *testing.T) {
	srv := newTestServer(t)
	body := `{"hintId":"hint-topbar-nav","reason":"x"}`

	rec := do(t, srv.Mux, http.MethodPost, "/api/hints/ignore", "viewer", body)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("viewer ignore status = %d, want 403", rec.Code)
	}

	rec = do(t, srv.Mux, http.MethodPost, "/api/hints/ignore", "", body)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("anonymous ignore status = %d, want 403", rec.Code)
	}
}

func TestReviewerUpdateFailureKeepsOldHint(t *testing.T) {
	srv := newTestServer(t)
	body := `{"hintId":"hint-cta-primary","newDescription":"青绿色按钮","actor":"tester"}`

	rec := do(t, srv.Mux, http.MethodPost, "/api/hints/update", "reviewer", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d body=%s", rec.Code, rec.Body.String())
	}

	var payload struct {
		Decision struct {
			Outcome     string `json:"outcome"`
			StatusAfter string `json:"statusAfter"`
			Error       string `json:"error"`
		} `json:"decision"`
		HintStates []struct {
			ID          string `json:"id"`
			Status      string `json:"status"`
			Description string `json:"description"`
		} `json:"hintStates"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode update: %v", err)
	}
	if payload.Decision.Outcome != "update_failed_kept_old" || payload.Decision.StatusAfter != "expired" {
		t.Fatalf("unexpected decision: %+v", payload.Decision)
	}
	for _, h := range payload.HintStates {
		if h.ID == "hint-cta-primary" {
			if h.Status != "expired" || h.Description == "青绿色按钮" {
				t.Fatalf("old hint not preserved: %+v", h)
			}
			return
		}
	}
	t.Fatal("cta hint missing from response")
}

func TestExportRejectsEmptyPath(t *testing.T) {
	srv := newTestServer(t)
	rec := do(t, srv.Mux, http.MethodPost, "/api/export", "viewer", `{"path":""}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty export path status = %d, want 400", rec.Code)
	}
}
