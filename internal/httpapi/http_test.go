package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"memoryreview/internal/domain"
	"memoryreview/internal/httpapi"
	"memoryreview/internal/service"
)

type envelope struct {
	ServiceVersion string          `json:"service_version"`
	GoVersion      string          `json:"go_version"`
	SchemaVersion  int             `json:"schema_version"`
	Status         string          `json:"status"`
	Detail         string          `json:"detail"`
	Data           json.RawMessage `json:"data"`
}

func newHTTP(t *testing.T) (*httptest.Server, *service.Service) {
	t.Helper()
	svc, err := service.New(t.TempDir(), service.WithClock(func() time.Time {
		return time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	}))
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	server := httptest.NewServer(httpapi.New(svc).Handler())
	t.Cleanup(server.Close)
	return server, svc
}

func request(t *testing.T, client *http.Client, method, url string, body any) (int, envelope) {
	t.Helper()
	var raw []byte
	var err error
	if body != nil {
		raw, err = json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
	}
	req, err := http.NewRequest(method, url, bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("perform request: %v", err)
	}
	defer resp.Body.Close()
	var env envelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return resp.StatusCode, env
}

func submitBody(key, content string) map[string]any {
	return map[string]any{
		"user_id":    "user-http",
		"memory_key": key,
		"content":    content,
		"source": map[string]any{
			"kind":    "chat",
			"ref":     "http-message-1",
			"excerpt": content,
		},
		"purpose": "personalize responses",
	}
}

func TestHTTPQueueShowsSourceAndPurpose(t *testing.T) {
	server, _ := newHTTP(t)
	code, env := request(t, server.Client(), http.MethodPost, server.URL+"/api/v1/candidates",
		submitBody("health", "Peanut allergy, severity needs review"))
	if code != http.StatusCreated || env.Status != "queued" {
		t.Fatalf("submit response: code=%d body=%+v", code, env)
	}
	var item service.ReviewItem
	if err := json.Unmarshal(env.Data, &item); err != nil {
		t.Fatalf("decode review item: %v", err)
	}
	if item.Queue != domain.QueueHigh || item.Source.Kind != "chat" || item.Purpose == "" {
		t.Fatalf("queued item lost routing or provenance: %+v", item)
	}

	code, env = request(t, server.Client(), http.MethodGet,
		server.URL+"/api/v1/reviews?queue=high&status=pending", nil)
	if code != http.StatusOK {
		t.Fatalf("list reviews: code=%d body=%+v", code, env)
	}
	var list struct {
		Count   int                  `json:"count"`
		Reviews []service.ReviewItem `json:"reviews"`
	}
	if err := json.Unmarshal(env.Data, &list); err != nil {
		t.Fatalf("decode review list: %v", err)
	}
	if list.Count != 1 || len(list.Reviews) != 1 || list.Reviews[0].Purpose == "" {
		t.Fatalf("review list hides source/purpose: %+v", list)
	}

	code, env = request(t, server.Client(), http.MethodGet,
		server.URL+"/api/v1/reviews/"+item.ID, nil)
	if code != http.StatusOK {
		t.Fatalf("get review: code=%d body=%+v", code, env)
	}
	var direct service.ReviewItem
	if err := json.Unmarshal(env.Data, &direct); err != nil {
		t.Fatalf("decode direct review: %v", err)
	}
	if direct.Source.Ref != "http-message-1" || direct.Purpose == "" {
		t.Fatalf("direct review hides source/purpose: %+v", direct)
	}
}

func TestHTTPApprovalArchiveAndDuplicateConflict(t *testing.T) {
	server, _ := newHTTP(t)
	code, env := request(t, server.Client(), http.MethodPost, server.URL+"/api/v1/candidates",
		submitBody("theme", "Prefers dark mode"))
	if code != http.StatusCreated {
		t.Fatalf("submit: code=%d body=%+v", code, env)
	}
	var first service.ReviewItem
	if err := json.Unmarshal(env.Data, &first); err != nil {
		t.Fatal(err)
	}
	oldExpiry := "2026-12-08T00:00:00Z"
	code, env = request(t, server.Client(), http.MethodPost,
		server.URL+"/api/v1/reviews/"+first.ID+"/approve", map[string]any{
			"reviewer_id": "reviewer-old",
			"comment":     "old approved comment",
			"expires_at":  oldExpiry,
		})
	if code != http.StatusOK || env.Status != "approved" {
		t.Fatalf("approve: code=%d body=%+v", code, env)
	}
	var approved struct {
		Memory struct {
			Version int `json:"version"`
		} `json:"memory"`
	}
	if err := json.Unmarshal(env.Data, &approved); err != nil {
		t.Fatalf("decode approval: %v", err)
	}
	if approved.Memory.Version != 1 {
		t.Fatalf("unexpected first version: %+v", approved)
	}

	secondBody := submitBody("theme", "Prefers light mode")
	code, env = request(t, server.Client(), http.MethodPost, server.URL+"/api/v1/candidates", secondBody)
	if code != http.StatusCreated {
		t.Fatalf("submit replacement: code=%d body=%+v", code, env)
	}
	var second service.ReviewItem
	if err := json.Unmarshal(env.Data, &second); err != nil {
		t.Fatal(err)
	}
	code, _ = request(t, server.Client(), http.MethodPost,
		server.URL+"/api/v1/reviews/"+second.ID+"/approve", map[string]any{
			"reviewer_id": "reviewer-new",
			"comment":     "new approved comment",
			"expires_at":  "2026-12-09T00:00:00Z",
		})
	if code != http.StatusOK {
		t.Fatalf("approve replacement: code=%d", code)
	}
	code, env = request(t, server.Client(), http.MethodGet, server.URL+"/api/v1/archive", nil)
	if code != http.StatusOK {
		t.Fatalf("get archive: code=%d body=%+v", code, env)
	}
	var archive struct {
		Records []domain.ArchiveRecord `json:"records"`
	}
	if err := json.Unmarshal(env.Data, &archive); err != nil {
		t.Fatal(err)
	}
	foundOld := false
	for _, record := range archive.Records {
		if record.RecordType == "memory_version" && record.PreviousReviewComment == "old approved comment" {
			foundOld = true
		}
	}
	if !foundOld {
		t.Fatalf("archive did not preserve old review/validity: %+v", archive.Records)
	}

	code, env = request(t, server.Client(), http.MethodPost,
		server.URL+"/api/v1/reviews/"+second.ID+"/approve", map[string]any{
			"reviewer_id": "duplicate",
			"comment":     "duplicate",
		})
	if code != http.StatusConflict || env.Status != "conflict" {
		t.Fatalf("duplicate approval: code=%d body=%+v", code, env)
	}
}
