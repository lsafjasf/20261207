package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"memorytrace/internal/domain"
	"memorytrace/internal/service"
	"memorytrace/internal/store"
)

func newTestServer(t *testing.T) (*Server, *service.Service) {
	t.Helper()
	clock := service.NewMockClock(time.Date(2026, 12, 7, 9, 0, 0, 0, time.FixedZone("CST", 8*3600)))
	svc, err := service.New(clock, store.New(t.TempDir()))
	if err != nil {
		t.Fatalf("service.New: %v", err)
	}
	if _, err := svc.SeedMock(); err != nil {
		t.Fatalf("SeedMock: %v", err)
	}
	return New(svc), svc
}

func request(t *testing.T, handler http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var raw []byte
	if body != nil {
		var err error
		raw, err = json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func decodeResponse[T any](t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) T {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status=%d, want %d; body=%s", rec.Code, wantStatus, rec.Body.String())
	}
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, rec.Body.String())
	}
	return out
}

func TestHealthAndGenerationFlow(t *testing.T) {
	server, _ := newTestServer(t)
	handler := server.Handler()
	health := decodeResponse[map[string]any](t, request(t, handler, http.MethodGet, "/healthz", nil), http.StatusOK)
	if health["go_version"] == "" || health["service_version"] != domain.ServiceVersion {
		t.Fatalf("health envelope incomplete: %+v", health)
	}

	generated := decodeResponse[service.GenerateResult](t, request(t, handler, http.MethodPost, "/v1/answers", map[string]any{
		"question": "退款期限是几天？", "caller": "alice", "lease_ttl_seconds": 7200,
	}), http.StatusCreated)
	if generated.Answer == nil || len(generated.Answer.Sentences) != 2 || len(generated.Conflicts) != 1 {
		t.Fatalf("generation response wrong: %+v", generated)
	}
	answer := generated.Answer
	trace := decodeResponse[domain.SentenceTrace](t, request(t, handler, http.MethodGet,
		"/v1/answers/"+answer.ID+"/sentences/"+answer.Sentences[0].ID+"/trace", nil), http.StatusOK)
	if !trace.Valid || len(trace.Influences) != 1 {
		t.Fatalf("trace response wrong: %+v", trace)
	}

	started := decodeResponse[domain.Answer](t, request(t, handler, http.MethodPost,
		"/v1/answers/"+answer.ID+"/review/start", map[string]any{"actor": "reviewer"}), http.StatusOK)
	if started.Status != domain.AnswerReviewing {
		t.Fatalf("review not started: %+v", started)
	}
	progress := decodeResponse[domain.ReviewProgress](t, request(t, handler, http.MethodGet,
		"/v1/answers/"+answer.ID+"/review", nil), http.StatusOK)
	if progress.NextSentenceID != answer.Sentences[0].ID || progress.Pending != 2 {
		t.Fatalf("progress wrong: %+v", progress)
	}

	outOfOrder := request(t, handler, http.MethodPost,
		"/v1/answers/"+answer.ID+"/sentences/"+answer.Sentences[1].ID+"/review",
		map[string]any{"decision": "confirm", "actor": "reviewer"})
	if outOfOrder.Code != http.StatusConflict {
		t.Fatalf("out-of-order status=%d, want 409; body=%s", outOfOrder.Code, outOfOrder.Body.String())
	}

	reviewed := decodeResponse[service.ReviewResult](t, request(t, handler, http.MethodPost,
		"/v1/answers/"+answer.ID+"/sentences/"+answer.Sentences[0].ID+"/review",
		map[string]any{"decision": "confirm", "actor": "reviewer", "reason": "采用门户公告"}), http.StatusOK)
	if reviewed.Progress.Confirmed != 1 || reviewed.Progress.Rejected != 1 {
		t.Fatalf("review result wrong: %+v", reviewed.Progress)
	}
}

func TestRevokeAndSourceDeleteHTTP(t *testing.T) {
	server, svc := newTestServer(t)
	handler := server.Handler()
	generated := decodeResponse[service.GenerateResult](t, request(t, handler, http.MethodPost, "/v1/answers", map[string]any{
		"question": "退款期限是几天？", "caller": "alice",
	}), http.StatusCreated)
	answer := generated.Answer
	if _, err := svc.StartReview(answer.ID, "reviewer"); err != nil {
		t.Fatalf("StartReview: %v", err)
	}
	if _, err := svc.ReviewSentence(answer.ID, answer.Sentences[0].ID, service.ReviewDecisionRequest{
		Decision: "confirm", Actor: "reviewer",
	}); err != nil {
		t.Fatalf("ReviewSentence: %v", err)
	}
	memoryID := answer.Sentences[0].Bindings[0].MemoryID
	revoked := decodeResponse[service.RevokeResult](t, request(t, handler, http.MethodPost,
		"/v1/memories/"+memoryID+"/revoke", map[string]any{"actor": "admin", "reason": "用户撤回"}), http.StatusOK)
	if revoked.Invalidated == 0 {
		t.Fatalf("revoke did not invalidate: %+v", revoked)
	}
	trace := decodeResponse[domain.SentenceTrace](t, request(t, handler, http.MethodGet,
		"/v1/sentences/"+answer.Sentences[0].ID+"/trace", nil), http.StatusOK)
	if trace.Valid || !strings.Contains(trace.InvalidReason, "revoked") {
		t.Fatalf("trace after revoke wrong: %+v", trace)
	}
	missing := request(t, handler, http.MethodPost, "/v1/memories/NOPE/revoke", map[string]any{"actor": "admin"})
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing memory status=%d, want 404", missing.Code)
	}
}

func TestSourceDeletionHTTPAndHistoryEndpoints(t *testing.T) {
	server, svc := newTestServer(t)
	handler := server.Handler()
	generated := decodeResponse[service.GenerateResult](t, request(t, handler, http.MethodPost, "/v1/answers", map[string]any{
		"question": "退款期限是几天？", "caller": "alice",
	}), http.StatusCreated)
	answer := generated.Answer
	if _, err := svc.StartReview(answer.ID, "reviewer"); err != nil {
		t.Fatalf("StartReview: %v", err)
	}
	if _, err := svc.ReviewSentence(answer.ID, answer.Sentences[0].ID, service.ReviewDecisionRequest{
		Decision: "confirm", Actor: "reviewer",
	}); err != nil {
		t.Fatalf("ReviewSentence: %v", err)
	}
	deleted := decodeResponse[service.SourceDeleteResult](t, request(t, handler, http.MethodPost,
		"/v1/sources/SRC-PORTAL/delete", map[string]any{
			"actor": "ops", "reason": "门户下线", "caller": "operator-7",
		}), http.StatusOK)
	if deleted.ConflictPending != 1 || len(deleted.Leases) != 1 || deleted.Leases[0].Holder != "alice" {
		t.Fatalf("source deletion response wrong: %+v", deleted)
	}
	archives := decodeResponse[[]*domain.Archive](t, request(t, handler, http.MethodGet, "/v1/archives", nil), http.StatusOK)
	if len(archives) != 1 || archives[0].Dedupe.SentencesBefore != 2 {
		t.Fatalf("archives endpoint wrong: %+v", archives)
	}
	runs := decodeResponse[[]*domain.RegenerationRun](t, request(t, handler, http.MethodGet, "/v1/regenerations", nil), http.StatusOK)
	if len(runs) != 1 || !runs[0].ConflictDetected || runs[0].LeaseID != answer.LeaseID {
		t.Fatalf("regenerations endpoint wrong: %+v", runs)
	}
}
