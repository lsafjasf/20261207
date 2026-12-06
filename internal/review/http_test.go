package review

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func newHTTPTestServer(t *testing.T) (*HTTPServer, *httptest.Server) {
	t.Helper()
	service, err := NewService(NewStore(filepath.Join(t.TempDir(), "state.json")))
	if err != nil {
		t.Fatal(err)
	}
	server := NewHTTPServer(service)
	testServer := httptest.NewServer(server.Handler())
	t.Cleanup(testServer.Close)
	return server, testServer
}

func httpJSON(t *testing.T, method, url string, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	request, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	var decoded map[string]any
	_ = json.Unmarshal(data, &decoded)
	return response.StatusCode, decoded
}

func TestHTTPEndToEndRoutesAndEmbeddedConsole(t *testing.T) {
	_, server := newHTTPTestServer(t)
	response, err := http.Get(server.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", response.StatusCode)
	}
	response.Body.Close()

	indexResponse, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	indexBody, _ := io.ReadAll(indexResponse.Body)
	indexResponse.Body.Close()
	if indexResponse.StatusCode != http.StatusOK || !strings.Contains(string(indexBody), "reviewdedupe") {
		t.Fatalf("index status=%d body contains title=%v", indexResponse.StatusCode, strings.Contains(string(indexBody), "reviewdedupe"))
	}

	submission := map[string]any{
		"id": "http-sub-1", "repo": "http/repo", "round": 1,
		"submitted_at": "2026-12-07T01:00:00+08:00",
		"revision":     map[string]any{"id": "rev-1", "commit_sha": strings.Repeat("a", 40), "kind": "initial"},
		"comments": []map[string]any{{
			"id": "http-ext-1", "path": "api.go", "line": 12, "issue_type": "bug",
			"suggested_version": "v1", "title": "HTTP comment", "body": "body",
		}},
	}
	status, payload := httpJSON(t, http.MethodPost, server.URL+"/api/submissions", submission)
	if status != http.StatusOK {
		t.Fatalf("submit status=%d payload=%+v", status, payload)
	}
	comments, ok := payload["comments"].([]any)
	if !ok || len(comments) != 1 {
		t.Fatalf("submit report comments = %+v", payload["comments"])
	}
	comment := comments[0].(map[string]any)
	commentID, _ := comment["id"].(string)
	if commentID == "" {
		t.Fatalf("comment id missing: %+v", comment)
	}

	status, list := httpJSON(t, http.MethodGet, server.URL+"/api/comments?repo=http/repo", nil)
	if status != http.StatusOK || len(list["comments"].([]any)) != 1 {
		t.Fatalf("list status=%d payload=%+v", status, list)
	}

	action := map[string]any{"id": "http-act-1", "type": "assign", "actor": "tester", "assignee": "web-owner"}
	status, actionPayload := httpJSON(t, http.MethodPost, server.URL+"/api/comments/"+commentID+"/actions", action)
	if status != http.StatusOK {
		t.Fatalf("action status=%d payload=%+v", status, actionPayload)
	}
	returnedComment := actionPayload["comment"].(map[string]any)
	if returnedComment["assignee"] != "web-owner" {
		t.Fatalf("assignee = %v", returnedComment["assignee"])
	}

	lease := map[string]any{"id": "http-lease", "resource": "repo:http/repo", "owner": "http-worker", "ttl_seconds": 120}
	status, leasePayload := httpJSON(t, http.MethodPost, server.URL+"/api/leases", lease)
	if status != http.StatusCreated || leasePayload["id"] != "http-lease" {
		t.Fatalf("lease status=%d payload=%+v", status, leasePayload)
	}

	status, missing := httpJSON(t, http.MethodGet, server.URL+"/api/comments/does-not-exist", nil)
	if status != http.StatusNotFound || missing["error"] == nil {
		t.Fatalf("missing comment status=%d payload=%+v", status, missing)
	}
}
