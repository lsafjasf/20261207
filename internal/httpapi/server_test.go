package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"memoryd/internal/mock"
	"memoryd/internal/model"
	"memoryd/internal/service"
	"memoryd/internal/store"
)

func TestHTTPRejectsOldSessionReplayAndReturnsBlockLocation(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	svc := service.NewWithClock(st, mock.New(), func() time.Time { return now })
	server := httptest.NewServer(New(svc, mock.New()))
	defer server.Close()

	checkHealth(t, server.URL)
	create := map[string]any{
		"operator": "seed",
		"memory": map[string]any{
			"id": "mem-http", "kind": "preference", "content": "dark mode", "version": 2,
		},
	}
	if status := postJSON(t, server.URL+"/api/memories", create, nil); status != http.StatusCreated {
		t.Fatalf("create status = %d", status)
	}
	if status := doJSON(t, http.MethodDelete, server.URL+"/api/memories/mem-http",
		map[string]any{"operator": "user", "reason": "privacy"}, nil); status != http.StatusOK {
		t.Fatalf("delete status = %d", status)
	}

	old := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	replay := model.IngestRequest{
		Operator: "replayer", OriginVersion: 2, CapturedAt: old,
		Memories: []model.MemoryInput{{
			ID: "mem-http", Kind: "preference", Content: "dark mode",
			Version: 2, CapturedAt: &old,
		}},
	}
	var result model.IngestResult
	status := postJSON(t, server.URL+"/api/sessions/sess-1/replay", replay, &result)
	if status != http.StatusConflict {
		t.Fatalf("replay status = %d", status)
	}
	if result.Receipt == nil || result.Receipt.Status != model.ReceiptBlocked {
		t.Fatalf("replay receipt = %+v", result.Receipt)
	}
	if result.Receipt.BlockedAt == nil || result.Receipt.BlockedAt.Path != "memories[0]" {
		t.Fatalf("blocked_at = %+v", result.Receipt.BlockedAt)
	}

	var receipt model.Receipt
	status = getJSON(t, server.URL+"/api/receipts/"+result.Receipt.ID, &receipt)
	if status != http.StatusOK || receipt.Version != result.Receipt.Version {
		t.Fatalf("receipt lookup status=%d receipt=%+v", status, receipt)
	}
}

func checkHealth(t *testing.T, base string) {
	t.Helper()
	response, err := http.Get(base + "/healthz")
	if err != nil {
		t.Fatalf("health: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", response.StatusCode)
	}
}

func postJSON(t *testing.T, url string, value any, out any) int {
	t.Helper()
	return doJSON(t, http.MethodPost, url, value, out)
}

func getJSON(t *testing.T, url string, out any) int {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer response.Body.Close()
	if out != nil {
		if err := json.NewDecoder(response.Body).Decode(out); err != nil {
			t.Fatalf("decode GET response: %v", err)
		}
	}
	return response.StatusCode
}

func doJSON(t *testing.T, method, url string, value any, out any) int {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	request, err := http.NewRequest(method, url, bytes.NewReader(data))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer response.Body.Close()
	if out != nil {
		if err := json.NewDecoder(response.Body).Decode(out); err != nil {
			t.Fatalf("decode response: %v", err)
		}
	}
	return response.StatusCode
}
