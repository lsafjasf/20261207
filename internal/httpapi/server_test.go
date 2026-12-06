package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lsafjasf/20261207/internal/engine"
	"github.com/lsafjasf/20261207/internal/httpapi"
	"github.com/lsafjasf/20261207/internal/mock"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	eng, err := engine.New(t.TempDir(), mock.New(), time.Now)
	if err != nil {
		t.Fatalf("engine: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httptest.NewServer(httpapi.New(eng, logger).Handler())
	t.Cleanup(srv.Close)
	return srv
}

func doRequest(t *testing.T, method, url string, body any) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, raw
}

func decodeMap(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("decode object %s: %v", string(raw), err)
	}
	return m
}

func decodeList(t *testing.T, raw []byte) []any {
	t.Helper()
	var list []any
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatalf("decode list %s: %v", string(raw), err)
	}
	return list
}

func TestHTTPEndToEndScenario(t *testing.T) {
	srv := newTestServer(t)
	base := srv.URL

	if status, raw := doRequest(t, http.MethodGet, base+"/healthz", nil); status != 200 {
		t.Fatalf("healthz status=%d body=%s", status, raw)
	} else if decodeMap(t, raw)["status"] != "ok" {
		t.Fatalf("healthz body=%s", raw)
	}

	if status, raw := doRequest(t, http.MethodPost, base+"/api/scenario/seed", nil); status != 200 {
		t.Fatalf("seed status=%d body=%s", status, raw)
	}

	if status, _ := doRequest(t, http.MethodPost, base+"/api/mock/faults",
		map[string]any{"object_id": engine.NodeRecVideos, "fault": true, "message": "503"}); status != 200 {
		t.Fatalf("fault injection status")
	}

	status, raw := doRequest(t, http.MethodPost, base+"/api/preferences/correct", map[string]any{
		"user_id": engine.UserID, "key": engine.PreferenceKey,
		"new_value": "rust", "reason": "http test", "operator": "tester",
	})
	if status != 200 {
		t.Fatalf("correct status=%d body=%s", status, raw)
	}
	report := decodeMap(t, raw)
	entries, _ := report["entries"].([]any)
	if len(entries) != 9 {
		t.Fatalf("report entries = %d, want 9", len(entries))
	}

	status, queueRaw := doRequest(t, http.MethodGet, base+"/api/queue?status=open", nil)
	if status != 200 {
		t.Fatalf("queue status=%d", status)
	}
	queue := decodeList(t, queueRaw)
	if len(queue) != 1 {
		t.Fatalf("open queue = %d items, want 1", len(queue))
	}

	if status, _ := doRequest(t, http.MethodPost, base+"/api/mock/faults",
		map[string]any{"object_id": engine.NodeRecVideos, "fault": false}); status != 200 {
		t.Fatalf("clear fault status")
	}
	status, retryRaw := doRequest(t, http.MethodPost, base+"/api/queue/retry",
		map[string]any{"object_id": engine.NodeRecVideos})
	if status != 200 {
		t.Fatalf("retry status=%d body=%s", status, retryRaw)
	}
	retry := decodeMap(t, retryRaw)
	if retry["ok"] != true {
		t.Fatalf("retry not ok: %s", retryRaw)
	}

	for _, path := range []string{"/api/graph", "/api/objects", "/api/corrections",
		"/api/locks", "/api/rollbacks", "/api/history", "/api/reports", "/api/queue"} {
		status, _ := doRequest(t, http.MethodGet, base+path, nil)
		if status != 200 {
			t.Fatalf("GET %s status = %d", path, status)
		}
	}

	if status, _ := doRequest(t, http.MethodGet, base+"/api/objects/does-not-exist", nil); status != 404 {
		t.Fatalf("missing object status = %d, want 404", status)
	}

	resp, err := http.Post(base+"/api/preferences/correct", "application/json",
		strings.NewReader(`{"key":"feed.topic","new_value":""}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Fatalf("empty value status = %d, want 400", resp.StatusCode)
	}
}
