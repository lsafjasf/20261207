package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"changenotes/internal/httpapi"
	"changenotes/internal/seed"
	"changenotes/internal/service"
	"changenotes/internal/store"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := seed.Load(st); err != nil {
		t.Fatal(err)
	}
	return httpapi.New(service.New(st)).Handler()
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var decoded map[string]any
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &decoded)
	}
	return rec.Code, decoded
}

func TestHTTPFullWorkflow(t *testing.T) {
	h := newTestServer(t)

	if code, _ := doJSON(t, h, "GET", "/healthz", nil); code != http.StatusOK {
		t.Fatalf("healthz status=%d", code)
	}
	if code, rels := doJSON(t, h, "GET", "/v1/releases", nil); code != http.StatusOK {
		t.Fatalf("list releases status=%d", code)
	} else if len(rels["releases"].([]any)) != 2 {
		t.Fatalf("expected 2 seeded releases, got %v", rels["releases"])
	}

	// Review before recovery is a conflict.
	if code, _ := doJSON(t, h, "POST", "/v1/releases/v2.4.0/review/start", map[string]any{"actor": "t"}); code != http.StatusConflict {
		t.Fatalf("review-before-recover status=%d want 409", code)
	}

	code, rec := doJSON(t, h, "POST", "/v1/releases/v2.4.0/recover", map[string]any{"actor": "t"})
	if code != http.StatusOK {
		t.Fatalf("recover status=%d body=%v", code, rec)
	}
	if rec["created"].(float64) != 7 {
		t.Fatalf("created=%v want 7", rec["created"])
	}

	if code, view := doJSON(t, h, "GET", "/v1/releases/v2.4.0", nil); code != http.StatusOK {
		t.Fatalf("get release status=%d", code)
	} else if view["stage"] != "recovered" {
		t.Fatalf("stage=%v", view["stage"])
	}

	if code, _ := doJSON(t, h, "POST", "/v1/releases/v2.4.0/review/start", map[string]any{"actor": "lead"}); code != http.StatusOK {
		t.Fatalf("start review status=%d", code)
	}

	order := []string{
		"P-incident-INC-2041", "P-rollback-RB-2041", "P-commit-C-2401",
		"P-commit-C-2402", "P-commit-C-2403", "P-incident-INC-2042", "P-commit-C-2400",
	}
	if code, view := doJSON(t, h, "POST", "/v1/releases/v2.4.0/order", map[string]any{"order": order, "actor": "op"}); code != http.StatusOK {
		t.Fatalf("reorder status=%d body=%v", code, view)
	}
	// Bad order references unknown paragraph -> 404.
	if code, _ := doJSON(t, h, "POST", "/v1/releases/v2.4.0/order", map[string]any{"order": []string{"P-nope"}}); code != http.StatusNotFound {
		t.Fatalf("bad order status=%d want 404", code)
	}

	// Approve one paragraph via the review endpoint.
	code, p := doJSON(t, h, "POST", "/v1/releases/v2.4.0/paragraphs/P-commit-C-2401/review",
		map[string]any{"decision": "approve", "actor": "lead", "comment": "ok"})
	if code != http.StatusOK || p["state"] != "approved" {
		t.Fatalf("review paragraph code=%d body=%v", code, p)
	}
	// Invalid decision -> 400.
	if code, _ := doJSON(t, h, "POST", "/v1/releases/v2.4.0/paragraphs/P-commit-C-2401/review",
		map[string]any{"decision": "maybe"}); code != http.StatusBadRequest {
		t.Fatalf("bad decision status=%d want 400", code)
	}

	code, d := doJSON(t, h, "POST", "/v1/releases/v2.4.0/deliver", map[string]any{"actor": "pub"})
	if code != http.StatusOK {
		t.Fatalf("deliver status=%d body=%v", code, d)
	}
	if d["item_count"].(float64) != 8 {
		t.Fatalf("item_count=%v want 8", d["item_count"])
	}
	dedup := d["dedup"].(map[string]any)
	if dedup["duplicate_entries_removed"].(float64) != 5 {
		t.Fatalf("duplicates removed=%v", dedup["duplicate_entries_removed"])
	}
	if d["file_path"] == "" {
		t.Fatal("delivery file_path missing")
	}

	code, got := doJSON(t, h, "GET", "/v1/releases/v2.4.0/delivery", nil)
	if code != http.StatusOK || got["revision"].(float64) != 1 {
		t.Fatalf("get delivery code=%d body=%v", code, got)
	}

	// Conflict summary from local mock.
	code, sum := doJSON(t, h, "GET", "/v1/conflicts/summary?release=v2.4.0", nil)
	if code != http.StatusOK || sum["total"].(float64) != 4 {
		t.Fatalf("conflict summary code=%d body=%v", code, sum)
	}

	// Withdraw one paragraph through the API.
	code, wr := doJSON(t, h, "POST", "/v1/withdrawals", map[string]any{
		"release_version": "v2.4.0", "target_type": "paragraph",
		"target_id": "P-commit-C-2403", "reason": "重写", "actor": "reviewer",
	})
	if code != http.StatusOK {
		t.Fatalf("withdraw code=%d body=%v", code, wr)
	}
	affected := wr["affected_paragraphs"].([]any)
	if len(affected) != 1 {
		t.Fatalf("affected=%d want 1", len(affected))
	}

	// Revoke rollback through the API and verify retained failure record.
	code, rd := doJSON(t, h, "POST", "/v1/rollbacks/RB-2041/revoke", map[string]any{
		"reason": "修复验证通过", "actor": "security",
	})
	if code != http.StatusOK {
		t.Fatalf("revoke code=%d body=%v", code, rd)
	}
	if rd["rollback"].(map[string]any)["status"] != "revoked" {
		t.Fatalf("rollback not revoked: %v", rd["rollback"])
	}
	if fr, ok := rd["failure_record"].(map[string]any); !ok || fr["id"] != "INC-2041" {
		t.Fatalf("failure record not retained: %v", rd["failure_record"])
	}
	if len(rd["affected_paragraphs"].([]any)) != 3 {
		t.Fatalf("affected paragraphs=%d want 3", len(rd["affected_paragraphs"].([]any)))
	}

	// Audit log and source listings are available.
	if code, audit := doJSON(t, h, "GET", "/v1/audit", nil); code != http.StatusOK || len(audit["events"].([]any)) < 5 {
		t.Fatalf("audit code=%d", code)
	}
	if code, incs := doJSON(t, h, "GET", "/v1/incidents", nil); code != http.StatusOK || len(incs["incidents"].([]any)) != 3 {
		t.Fatalf("incidents listing code=%d", code)
	}
	if code, rb := doJSON(t, h, "GET", "/v1/rollbacks/RB-2041", nil); code != http.StatusOK {
		t.Fatalf("get rollback code=%d body=%v", code, rb)
	}
	// Unknown resource -> 404.
	if code, _ := doJSON(t, h, "GET", "/v1/incidents/NOPE", nil); code != http.StatusNotFound {
		t.Fatalf("missing incident status=%d want 404", code)
	}
}

func TestHTTPValidationAndMethods(t *testing.T) {
	h := newTestServer(t)
	// Malformed JSON body -> 400.
	req := httptest.NewRequest("POST", "/v1/withdrawals", bytes.NewBufferString("{not-json"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed body status=%d want 400", rec.Code)
	}
	// Method not allowed is handled by ServeMux (405).
	if code, _ := doJSON(t, h, "DELETE", "/v1/releases", nil); code != http.StatusMethodNotAllowed {
		t.Fatalf("DELETE /v1/releases status=%d want 405", code)
	}
}
