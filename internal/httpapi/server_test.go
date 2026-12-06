package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path"
	"testing"

	"ocrfix/internal/confusable"
	"ocrfix/internal/engine"
	"ocrfix/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *engine.Engine) {
	t.Helper()
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	conf := confusable.New()
	eng := engine.New(st, conf)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := New(eng, conf, logger).Routes()
	return httptest.NewServer(handler), eng
}

func postJSON(t *testing.T, server *httptest.Server, url string, body any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	resp, err := http.Post(server.URL+url, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("post %s: %v", url, err)
	}
	defer resp.Body.Close()
	return resp.StatusCode, decode(t, resp)
}

func getJSON(t *testing.T, server *httptest.Server, url string) (int, map[string]any) {
	t.Helper()
	resp, err := http.Get(server.URL + url)
	if err != nil {
		t.Fatalf("get %s: %v", url, err)
	}
	defer resp.Body.Close()
	return resp.StatusCode, decode(t, resp)
}

func decode(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	var out map[string]any
	if len(raw) == 0 {
		return out
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode %q: %v", string(raw), err)
	}
	return out
}

func createDoc(t *testing.T, server *httptest.Server) string {
	t.Helper()
	status, body := postJSON(t, server, "/documents", map[string]any{
		"title": "扫描件",
		"fragments": []map[string]any{
			{"id": "f1", "kind": "paragraph", "text": "自已的晴天"},
			{"id": "f2", "kind": "paragraph", "text": "末日"},
		},
	})
	if status != http.StatusCreated {
		t.Fatalf("create document status %d body %v", status, body)
	}
	return body["id"].(string)
}

func TestHealthAndConfusable(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()

	status, body := getJSON(t, server, "/healthz")
	if status != http.StatusOK || body["status"] != "ok" {
		t.Fatalf("health = %d %v", status, body)
	}
	status, body = getJSON(t, server, path.Join("/confusable", "已"))
	if status != http.StatusOK {
		t.Fatalf("confusable status %d", status)
	}
	candidates, _ := body["candidates"].([]any)
	if len(candidates) == 0 {
		t.Fatalf("expected confusable candidates for 已")
	}
}

func TestFullCorrectionLifecycle(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()
	docID := createDoc(t, server)

	status, body := postJSON(t, server, "/documents/"+docID+"/derived", map[string]any{
		"kind":  "summary",
		"title": "摘要",
		"spans": []map[string]any{{"fragment_id": "f1", "start": 0, "end": 5}},
	})
	if status != http.StatusCreated {
		t.Fatalf("register derived %d %v", status, body)
	}
	derivedID := body["id"].(string)

	status, body = postJSON(t, server, "/documents/"+docID+"/corrections", map[string]any{
		"fragment_id": "f1", "offset": 1, "new_char": "己",
	})
	if status != http.StatusOK {
		t.Fatalf("correction %d %v", status, body)
	}
	affected, _ := body["affected_downstream"].([]any)
	if len(affected) != 1 {
		t.Fatalf("affected downstream = %v", affected)
	}

	status, body = getJSON(t, server, "/documents/"+docID+"/derived/"+derivedID)
	if status != http.StatusOK || body["stale"] != true {
		t.Fatalf("stale derived = %d %v", status, body)
	}

	status, body = postJSON(t, server, "/documents/"+docID+"/recompute", map[string]any{})
	if status != http.StatusOK {
		t.Fatalf("recompute %d %v", status, body)
	}
	if body["recomputed"].(float64) != 1 || body["skipped"].(float64) != 0 {
		t.Fatalf("recompute stats = %v", body)
	}

	status, body = getJSON(t, server, "/archive/history")
	if status != http.StatusOK || len(body["records"].([]any)) != 1 {
		t.Fatalf("history = %d %v", status, body)
	}
}

func TestBatchPartialFailureAndLock(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()
	docID := createDoc(t, server)

	status, body := postJSON(t, server, "/documents/"+docID+"/locks", map[string]any{
		"fragment_id": "f2", "offset": 0, "reason": "人工确认",
	})
	if status != http.StatusCreated {
		t.Fatalf("lock %d %v", status, body)
	}

	status, body = postJSON(t, server, "/documents/"+docID+"/corrections/batch", map[string]any{
		"corrections": []map[string]any{
			{"fragment_id": "f1", "offset": 1, "new_char": "己"},
			{"fragment_id": "f2", "offset": 0, "new_char": "未"},
			{"fragment_id": "f1", "offset": 99, "new_char": "x"},
		},
	})
	if status != http.StatusMultiStatus {
		t.Fatalf("batch status = %d want 207", status)
	}
	if body["applied"].(float64) != 1 || body["failed"].(float64) != 2 {
		t.Fatalf("batch counts = %v", body)
	}

	status, body = getJSON(t, server, "/documents/"+docID)
	if status != http.StatusOK {
		t.Fatalf("get doc %d", status)
	}
	fragments := body["fragments"].(map[string]any)
	f1 := fragments["f1"].(map[string]any)
	if f1["text"] != "自己的晴天" {
		t.Fatalf("applied correction rolled back? doc=%v", f1)
	}

	status, body = getJSON(t, server, "/archive/retries")
	if status != http.StatusOK {
		t.Fatalf("retries %d", status)
	}
	records := body["records"].([]any)
	if len(records) != 2 {
		t.Fatalf("expected locked + range retry records, got %v", records)
	}
}

func TestValidationAndNotFound(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()
	docID := createDoc(t, server)

	status, _ := postJSON(t, server, "/documents/"+docID+"/corrections", map[string]any{
		"fragment_id": "f1", "offset": 0, "new_char": "两个字",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("validation status = %d want 400", status)
	}
	status, _ = getJSON(t, server, "/documents/doc-missing")
	if status != http.StatusNotFound {
		t.Fatalf("missing doc status = %d want 404", status)
	}
}
