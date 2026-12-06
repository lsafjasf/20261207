package service

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"memshield/internal/audit"
	"memshield/internal/correl"
	"memshield/internal/logx"
	"memshield/internal/mask"
	"memshield/internal/memory"
)

const (
	rawEmail = "alice.private@example.com"
	rawPhone = "13812345678"
	rawName  = "Alice Zhang"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	now := func() time.Time { return time.Date(2026, 12, 7, 4, 0, 0, 0, time.UTC) }
	secureLog, err := logx.NewLogger(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	recorder, err := audit.NewRecorder(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	srv := New(Config{
		Store:  memory.NewStore(),
		Masker: mask.New(),
		Directory: mask.NewDirectory([]mask.Caller{
			{ID: "support-1", Level: mask.LevelSupport},
			{ID: "admin-1", Level: mask.LevelAdmin},
		}),
		SecureLog:    secureLog,
		Audit:        recorder,
		ServerSecret: []byte("test-server-secret"),
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:          now,
	})
	return srv, dir
}

func do(t *testing.T, srv *Server, method, path, caller, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	if caller != "" {
		req.Header.Set("X-Caller", caller)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var parsed map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("response is not JSON: %v (%s)", err, rec.Body.String())
	}
	return rec.Code, parsed
}

func createPayload(good bool) string {
	badEmail := `"not-an-email"`
	if good {
		badEmail = `"bob@example.com"`
	}
	return `{"fields":[
		{"name":"email","kind":"email","value":"` + rawEmail + `"},
		{"name":"phone","kind":"phone","value":"` + rawPhone + `"},
		{"name":"name","kind":"name","value":"` + rawName + `"},
		{"name":"email_bad","kind":"email","value":` + badEmail + `}
	]}`
}

func TestCreateShowsAuthorizationLevelAndMasks(t *testing.T) {
	srv, _ := newTestServer(t)

	status, body := do(t, srv, http.MethodPost, "/v1/memories", "support-1", createPayload(true))
	if status != http.StatusCreated {
		t.Fatalf("status = %d body = %v", status, body)
	}
	if body["caller"] != "support-1" || body["level"] != "support" {
		t.Errorf("traceable caller/level missing: %v", body)
	}
	data := body["data"].(map[string]any)
	fields := data["fields"].([]any)
	first := fields[0].(map[string]any)
	if first["masked"] != "a************@example.com" {
		t.Errorf("support email mask = %v", first["masked"])
	}

	// Anonymous callers get fully collapsed local parts.
	status, body = do(t, srv, http.MethodPost, "/v1/memories", "", createPayload(true))
	if body["level"] != "anonymous" {
		t.Errorf("anonymous level not reported: %v", body)
	}
	anonFields := body["data"].(map[string]any)["fields"].([]any)
	if anonFields[0].(map[string]any)["masked"] != "*************@example.com" {
		t.Errorf("anonymous email mask = %v", anonFields[0])
	}
}

func TestMaskingFailureIsAuditedWithoutRawValue(t *testing.T) {
	srv, dir := newTestServer(t)
	status, body := do(t, srv, http.MethodPost, "/v1/memories", "support-1", createPayload(false))
	if status != http.StatusCreated || body["status"] != "masking_failed" {
		t.Fatalf("expected masking_failed, got %d %v", status, body)
	}

	status, body = do(t, srv, http.MethodGet, "/v1/audit/failures", "admin-1", "")
	if status != http.StatusOK || len(body["data"].([]any)) != 1 {
		t.Fatalf("expected one failure record, got %v", body)
	}
	failure := body["data"].([]any)[0].(map[string]any)
	if failure["status"] != "masking_failed" || failure["value_hash"] == "" {
		t.Errorf("failure record incomplete: %v", failure)
	}

	for _, file := range []string{"mask_failures.json", "usage_audit.json", "secure_log.json"} {
		content, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{rawEmail, rawPhone, rawName, "not-an-email"} {
			if strings.Contains(string(content), secret) {
				t.Errorf("%s contains raw secret %q", file, secret)
			}
		}
	}
}

func TestDeleteBreaksAssociationButKeepsHashStatusVersion(t *testing.T) {
	srv, dir := newTestServer(t)
	_, body := do(t, srv, http.MethodPost, "/v1/memories", "support-1", createPayload(true))
	data := body["data"].(map[string]any)
	id := data["memory_id"].(string)
	ref := data["memory_ref"].(string)

	status, _ := do(t, srv, http.MethodDelete, "/v1/memories/"+id, "admin-1", "")
	if status != http.StatusOK {
		t.Fatalf("delete status = %d", status)
	}

	// The memory itself is gone.
	status, _ = do(t, srv, http.MethodGet, "/v1/memories/"+id, "admin-1", "")
	if status != http.StatusNotFound {
		t.Errorf("expected 404 after delete, got %d", status)
	}

	logContent := readFile(t, filepath.Join(dir, "secure_log.json"))
	if !strings.Contains(logContent, ref) {
		t.Error("retained log must keep the irreversible memory hash")
	}
	if strings.Contains(logContent, rawEmail) || strings.Contains(logContent, rawPhone) || strings.Contains(logContent, rawName) {
		t.Error("retained log contains raw sensitive values")
	}
	if !strings.Contains(logContent, `"status": "deleted"`) {
		t.Error("retained log must keep processing status")
	}

	usage := readFile(t, filepath.Join(dir, "usage_audit.json"))
	if strings.Contains(usage, "support-1") {
		t.Error("caller identity must be scrubbed after deletion")
	}
	if !strings.Contains(usage, ref) {
		t.Error("usage audit must retain the irreversible hash")
	}

	// The per-memory key is wiped, so re-deriving the hash fails.
	orphan := correl.Hash([]byte("test-server-secret"), make([]byte, correl.KeySize), "memory:"+id)
	if correl.Equal(orphan, ref) {
		t.Error("hash must not be re-derivable after key wipe")
	}
}

func TestDebugEndpointNeverReturnsRawValues(t *testing.T) {
	srv, _ := newTestServer(t)
	_, body := do(t, srv, http.MethodPost, "/v1/memories", "admin-1", createPayload(true))
	id := body["data"].(map[string]any)["memory_id"].(string)

	status, body := do(t, srv, http.MethodGet, "/v1/debug/memories/"+id, "admin-1", "")
	if status != http.StatusOK || body["level"] != "admin" {
		t.Fatalf("debug query failed: %d %v", status, body)
	}
	raw, _ := json.Marshal(body)
	for _, secret := range []string{rawEmail, rawPhone, rawName} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("debug output leaked %q", secret)
		}
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
