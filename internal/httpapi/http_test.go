package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"voicetask/internal/domain"
	"voicetask/internal/pipeline"
)

func newTestServer(t *testing.T) (http.Handler, *pipeline.Pipeline) {
	t.Helper()
	contacts := []domain.Contact{{ID: "c-wang", Name: "王敏", Aliases: []string{"王"}}}
	pipe := pipeline.New(contacts, t.TempDir())
	return New(pipe).Routes(), pipe
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	decoded := map[string]any{}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
			t.Fatalf("invalid JSON response %q: %v", rec.Body.String(), err)
		}
	}
	return rec, decoded
}

func TestEndToEndLowConfidenceContactBlocksAndPersistsEvidence(t *testing.T) {
	handler, pipe := newTestServer(t)

	rec, body := doJSON(t, handler, http.MethodPost, "/v1/voice-messages", map[string]any{
		"audio_id":    "audio-1",
		"speaker":     map[string]string{"id": "spk-1", "name": "小钱"},
		"range":       map[string]int64{"start_ms": 0, "end_ms": 5000},
		"accent":      "sichuan",
		"noise_level": 0.9,
		"pseudo_text": "请 王 明天 完成 发布 评审",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("ingest status=%d body=%s", rec.Code, rec.Body.String())
	}
	subMap := body["submission"].(map[string]any)
	subID := subMap["id"].(string)

	rec, subBody := doJSON(t, handler, http.MethodGet, "/v1/submissions/"+subID, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get submission: %d", rec.Code)
	}

	var itemID string
	for _, raw := range subBody["items"].([]any) {
		item := raw.(map[string]any)
		if item["kind"] == "assignee" {
			itemID = item["id"].(string)
			if item["auto_eligible"].(bool) {
				t.Fatal("low-confidence assignee must not be auto eligible")
			}
		}
	}
	if itemID == "" {
		t.Fatal("assignee item missing")
	}

	// 定稿前未显式确认低置信负责人：应返回 422 并写失败证据。
	rec, finalBody := doJSON(t, handler, http.MethodPost,
		"/v1/submissions/"+subID+"/finalize", map[string]string{"actor": "lead"})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", rec.Code, rec.Body.String())
	}
	if finalBody["blocked"] == nil {
		t.Fatal("blocked evidence expected in response")
	}

	paths, err := pipe.ListEmitted()
	if err != nil || len(paths) != 1 {
		t.Fatalf("expected one JSON file, got %v err=%v", paths, err)
	}
	if !strings.HasSuffix(filepath.Dir(paths[0]), filepath.Join("failures")) {
		t.Fatalf("failure evidence must be under failures/: %s", paths[0])
	}
}

func TestEndToEndItemByItemConfirmationCreatesTask(t *testing.T) {
	handler, _ := newTestServer(t)

	_, body := doJSON(t, handler, http.MethodPost, "/v1/voice-messages", map[string]any{
		"audio_id":    "audio-2",
		"speaker":     map[string]string{"id": "spk-2", "name": "小孙"},
		"range":       map[string]int64{"start_ms": 0, "end_ms": 4000},
		"accent":      "mandarin",
		"noise_level": 0.1,
		"pseudo_text": "请 王敏 周五 前 完成 合同 评审",
	})
	subID := body["submission"].(map[string]any)["id"].(string)

	_, subBody := doJSON(t, handler, http.MethodGet, "/v1/submissions/"+subID, nil)
	var deadlineID string
	for _, raw := range subBody["items"].([]any) {
		item := raw.(map[string]any)
		if item["kind"] == "deadline" {
			deadlineID = item["id"].(string)
		}
	}

	// 逐项驳回截止时间，再定稿：任务仍创建，但不带截止时间。
	rec, _ := doJSON(t, handler, http.MethodPost,
		"/v1/submissions/"+subID+"/items/"+deadlineID+"/decision",
		map[string]any{"confirm": false, "actor": "lead"})
	if rec.Code != http.StatusOK {
		t.Fatalf("decision failed: %d %s", rec.Code, rec.Body.String())
	}

	rec, finalBody := doJSON(t, handler, http.MethodPost,
		"/v1/submissions/"+subID+"/finalize", map[string]string{"actor": "lead"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	task := finalBody["task"].(map[string]any)
	if task["assignee_id"] != "c-wang" {
		t.Fatalf("assignee missing: %+v", task)
	}
	if task["due_date"] != nil && task["due_date"] != "" {
		t.Fatalf("rejected deadline must not be assigned: %+v", task["due_date"])
	}
}

func TestFinalizedSubmissionRejectsFurtherDecisions(t *testing.T) {
	handler, _ := newTestServer(t)
	_, body := doJSON(t, handler, http.MethodPost, "/v1/voice-messages", map[string]any{
		"audio_id":    "audio-3",
		"speaker":     map[string]string{"id": "spk-3", "name": "小李"},
		"range":       map[string]int64{"start_ms": 0, "end_ms": 2000},
		"accent":      "mandarin",
		"noise_level": 0.1,
		"pseudo_text": "请 王敏 明天 完成 文档 整理",
	})
	subID := body["submission"].(map[string]any)["id"].(string)

	rec, _ := doJSON(t, handler, http.MethodPost,
		"/v1/submissions/"+subID+"/finalize", map[string]string{"actor": "lead"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("finalize: %d %s", rec.Code, rec.Body.String())
	}

	rec, _ = doJSON(t, handler, http.MethodPost,
		"/v1/submissions/"+subID+"/items/whatever/decision",
		map[string]any{"confirm": true, "actor": "lead"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 after finalize, got %d", rec.Code)
	}
}

func TestHealthAndContacts(t *testing.T) {
	handler, _ := newTestServer(t)
	rec, body := doJSON(t, handler, http.MethodGet, "/healthz", nil)
	if rec.Code != http.StatusOK || body["status"] != "ok" {
		t.Fatalf("health check failed: %d %v", rec.Code, body)
	}
	rec, _ = doJSON(t, handler, http.MethodGet, "/v1/contacts", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("contacts failed: %d", rec.Code)
	}
}
