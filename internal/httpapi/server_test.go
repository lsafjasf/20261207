package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"memorymerge/internal/httpapi"
	"memorymerge/internal/memory"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	svc, err := memory.New(memory.Config{DataDir: t.TempDir()})
	if err != nil {
		t.Fatalf("service: %v", err)
	}
	server := httpapi.NewServer(svc, "")
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func requestJSON(t *testing.T, ts *httptest.Server, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, ts.URL+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var payload map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&payload)
	return resp.StatusCode, payload
}

func sampleSession(id string, items ...memory.SummaryItem) memory.SessionInput {
	return memory.SessionInput{
		SessionID:   id,
		Source:      "test",
		GeneratedAt: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC),
		Items:       items,
	}
}

func TestHealthAndIngestAndList(t *testing.T) {
	ts := newTestServer(t)

	code, body := requestJSON(t, ts, "GET", "/healthz", nil)
	if code != http.StatusOK || body["status"] != "ok" {
		t.Fatalf("health code=%d body=%v", code, body)
	}

	session := sampleSession("s1",
		memory.SummaryItem{ItemID: "a", Kind: memory.KindFact, Text: "服务使用 Go 1.24", Topic: "go", Value: "1.24"},
		memory.SummaryItem{ItemID: "b", Kind: memory.KindTask, Text: "临时任务", DueAt: ptr(time.Now().Add(time.Hour))},
	)
	code, body = requestJSON(t, ts, "POST", "/v1/ingest", session)
	if code != http.StatusOK {
		t.Fatalf("ingest code=%d body=%v", code, body)
	}
	result := body // decoded as map; created inside result? handler writes IngestResult directly
	created, _ := result["created"].([]any)
	if len(created) != 2 {
		t.Fatalf("created=%v want fact+task", result["created"])
	}

	code, body = requestJSON(t, ts, "GET", "/v1/memories?kind=fact", nil)
	if code != http.StatusOK {
		t.Fatalf("list facts code=%d", code)
	}
	mems, _ := body["memories"].([]any)
	if len(mems) != 1 {
		t.Fatalf("fact memories=%d", len(mems))
	}

	code, body = requestJSON(t, ts, "GET", "/v1/memories?kind=task", nil)
	mems, _ = body["memories"].([]any)
	if len(mems) != 1 {
		t.Fatalf("task memories=%d", len(mems))
	}

	code, _ = requestJSON(t, ts, "GET", "/v1/memories/mem-9999", nil)
	if code != http.StatusNotFound {
		t.Fatalf("missing memory code=%d want 404", code)
	}
}

func TestOperationPrepareConfirmOverHTTP(t *testing.T) {
	ts := newTestServer(t)
	s1 := sampleSession("s1", memory.SummaryItem{ItemID: "e1", Kind: memory.KindFact, Text: "笔记一", Topic: "t", Value: "v"})
	s2 := sampleSession("s2", memory.SummaryItem{ItemID: "e2", Kind: memory.KindFact, Text: "笔记二", Topic: "t", Value: "v"})
	requestJSON(t, ts, "POST", "/v1/ingest", s1)
	requestJSON(t, ts, "POST", "/v1/ingest", s2)

	listCode, listBody := requestJSON(t, ts, "GET", "/v1/memories?kind=fact", nil)
	if listCode != 200 {
		t.Fatal(listCode)
	}
	mems := listBody["memories"].([]any)
	id1 := mems[0].(map[string]any)["id"].(string)
	id2 := mems[1].(map[string]any)["id"].(string)

	code, body := requestJSON(t, ts, "POST", "/v1/operations/prepare", map[string]any{
		"type": "merge", "memory_ids": []string{id1, id2}, "canonical_text": "合并后的规范文本",
	})
	if code != http.StatusCreated {
		t.Fatalf("prepare code=%d body=%v", code, body)
	}
	op := body["operation"].(map[string]any)
	opID := op["id"].(string)
	token := op["token"].(string)

	code, body = requestJSON(t, ts, "POST", "/v1/operations/"+opID+"/confirm", map[string]any{"token": "wrong"})
	if code != http.StatusBadRequest {
		t.Fatalf("bad token code=%d body=%v", code, body)
	}
	code, body = requestJSON(t, ts, "POST", "/v1/operations/"+opID+"/confirm", map[string]any{"token": token})
	if code != http.StatusOK {
		t.Fatalf("confirm code=%d body=%v", code, body)
	}
	applied := body["operation"].(map[string]any)
	if applied["status"] != "applied" {
		t.Fatalf("status=%v", applied["status"])
	}
}

func TestDeletedSessionConflictOverHTTP(t *testing.T) {
	ts := newTestServer(t)
	session := sampleSession("gone", memory.SummaryItem{ItemID: "i", Kind: memory.KindFact, Text: "事实", Topic: "t", Value: "v"})
	if code, _ := requestJSON(t, ts, "POST", "/v1/ingest", session); code != 200 {
		t.Fatal("ingest")
	}
	if code, _ := requestJSON(t, ts, "DELETE", "/v1/sessions/gone", nil); code != 200 {
		t.Fatalf("delete session code=%d", code)
	}
	code, body := requestJSON(t, ts, "POST", "/v1/ingest", session)
	if code != http.StatusConflict {
		t.Fatalf("replay deleted code=%d want 409 body=%v", code, body)
	}
	errBody, ok := body["error"].(map[string]any)
	if !ok || errBody["code"] != "session_deleted" {
		t.Fatalf("error body=%v", body)
	}

	code, body = requestJSON(t, ts, "GET", "/v1/failures", nil)
	if code != 200 {
		t.Fatal(code)
	}
	failures := body["failures"].([]any)
	if len(failures) != 1 {
		t.Fatalf("failures=%d", len(failures))
	}

	code, body = requestJSON(t, ts, "POST", "/v1/ingest", map[string]any{"session_id": "x", "items": []any{map[string]any{"kind": "weird", "text": "x"}}})
	// Unknown kind is an item-level failure, session accepted (200) with rejected list.
	if code != 200 {
		t.Fatalf("bad item session code=%d body=%v", code, body)
	}
}

func TestInvalidJSONReturns400(t *testing.T) {
	ts := newTestServer(t)
	resp, err := http.Post(ts.URL+"/v1/ingest", "application/json", bytes.NewReader([]byte("{not json")))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad json status=%d", resp.StatusCode)
	}
}

func ptr[T any](v T) *T { return &v }
