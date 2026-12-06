package prefservice

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	archivePath := filepath.Join(t.TempDir(), "archive.json")
	service, err := NewService(archivePath, "../../mock/regions.json")
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	return service
}

func doJSON(t *testing.T, handler http.Handler, method, target string, body any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, target, reader)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	var decoded map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
			t.Fatalf("decode response %q: %v", rec.Body.String(), err)
		}
	}
	return rec.Code, decoded
}

func TestHTTPPreferenceConflictAndLocalize(t *testing.T) {
	service := newTestService(t)
	handler := service.Handler()

	longTerm := map[string]any{
		"userId": "u1", "kind": "language", "value": "zh-Hans",
		"source": "explicit", "scope": "user",
	}
	if code, _ := doJSON(t, handler, http.MethodPost, "/preferences", longTerm); code != http.StatusCreated {
		t.Fatalf("long-term create status = %d", code)
	}

	session := map[string]any{
		"userId": "u1", "kind": "language", "value": "en-US",
		"source": "session", "scope": "user", "sessionId": "sess-9",
	}
	code, body := doJSON(t, handler, http.MethodPost, "/preferences", session)
	if code != http.StatusConflict {
		t.Fatalf("session override status = %d", code)
	}
	if body["reason"] == nil {
		t.Fatal("conflict response must explain why session lost")
	}

	code, body = doJSON(t, handler, http.MethodGet, "/preferences/u1/localized?region=zh-CN", nil)
	if code != http.StatusOK {
		t.Fatalf("localize status = %d", code)
	}
	if body["language"] != "zh-Hans" {
		t.Fatalf("localized language must stay long-term, got %v", body["language"])
	}
	if body["greeting"] != "您好" {
		t.Fatalf("regional greeting not applied from mock, got %v", body["greeting"])
	}
}

func TestHTTPTaskLifecycleAndLock(t *testing.T) {
	service := newTestService(t)
	handler := service.Handler()

	code, body := doJSON(t, handler, http.MethodPost, "/tasks", map[string]any{"id": "job-7"})
	if code != http.StatusCreated {
		t.Fatalf("create task status = %d", code)
	}
	if body["state"] != "pending" {
		t.Fatalf("new task state = %v", body["state"])
	}

	if code, _ = doJSON(t, handler, http.MethodPost, "/tasks/job-7/lock", nil); code != http.StatusOK {
		t.Fatalf("lock status = %d", code)
	}
	if code, body = doJSON(t, handler, http.MethodPost, "/tasks/job-7/advance", map[string]any{"state": "running"}); code != http.StatusLocked {
		t.Fatalf("locked advance status = %d body=%v", code, body)
	}

	if code, _ = doJSON(t, handler, http.MethodPost, "/tasks/job-7/unlock", nil); code != http.StatusOK {
		t.Fatalf("unlock status = %d", code)
	}
	if code, body = doJSON(t, handler, http.MethodPost, "/tasks/job-7/advance", map[string]any{"state": "running"}); code != http.StatusOK {
		t.Fatalf("advance status = %d body=%v", code, body)
	}
}
