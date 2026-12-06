package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

type httpTestResult struct {
	Status int
	JSON   map[string]any
	Raw    []byte
}

func newHTTPTestServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	svc, dir := newTestService(t)
	server := httptest.NewServer(NewServer(svc))
	t.Cleanup(server.Close)
	return server, dir
}

func doHTTPJSON(t *testing.T, method, url string, headers map[string]string, body any) httpTestResult {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request %s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	result := httpTestResult{Status: resp.StatusCode, Raw: raw}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &result.JSON)
	}
	return result
}

func testHeaders(role string) map[string]string {
	return map[string]string{"X-User-Id": MockUserID, "X-Role": role}
}

func TestHTTPVersionedRoutesSourceProjectionAndSnapshots(t *testing.T) {
	server, dir := newHTTPTestServer(t)

	health := doHTTPJSON(t, http.MethodGet, server.URL+"/healthz", nil, nil)
	if health.Status != http.StatusOK || health.JSON["status"] != "ok" {
		t.Fatalf("health = %d %s", health.Status, health.Raw)
	}
	versions := doHTTPJSON(t, http.MethodGet, server.URL+"/api/versions", nil, nil)
	if versions.Status != http.StatusOK || versions.JSON["current"] != "v2" {
		t.Fatalf("versions = %d %s", versions.Status, versions.Raw)
	}
	interfaceVersions, _ := versions.JSON["interfaceVersions"].([]any)
	if len(interfaceVersions) != 2 {
		t.Fatalf("interface versions = %#v", versions.JSON["interfaceVersions"])
	}

	candidates := doHTTPJSON(t, http.MethodGet,
		server.URL+"/api/v1/candidates?projectId=proj-alpha&purpose=editor_style", testHeaders(RoleViewer), nil)
	if candidates.Status != http.StatusOK || candidates.JSON["count"].(float64) != 1 {
		t.Fatalf("v1 candidates = %d %s", candidates.Status, candidates.Raw)
	}
	firstCandidate := candidates.JSON["candidates"].([]any)[0].(map[string]any)
	source := firstCandidate["source"].(map[string]any)
	if source["redacted"] != true || source["reference"] != nil {
		t.Fatalf("viewer source should be redacted: %#v", source)
	}

	board := doHTTPJSON(t, http.MethodGet,
		server.URL+"/api/v2/source-board?purpose=editor_style", testHeaders(RoleViewer), nil)
	if board.Status != http.StatusOK || board.JSON["sourcePresentation"] != "side-by-side-sources" {
		t.Fatalf("v2 board = %d %s", board.Status, board.Raw)
	}
	boardPayload := board.JSON["board"].(map[string]any)
	if boardPayload["conflictCount"].(float64) != 1 {
		t.Fatalf("board conflict = %#v", boardPayload)
	}
	byInterface := doHTTPJSON(t, http.MethodGet,
		server.URL+"/api/source-board/by-interface?purpose=editor_style", testHeaders(RoleEditor), nil)
	if byInterface.Status != http.StatusOK {
		t.Fatalf("by-interface = %d %s", byInterface.Status, byInterface.Raw)
	}
	interfaces := byInterface.JSON["interfaces"].([]any)
	if len(interfaces) != 2 {
		t.Fatalf("parallel interfaces = %#v", byInterface.JSON["interfaces"])
	}

	session := doHTTPJSON(t, http.MethodPost, server.URL+"/api/v2/sessions", testHeaders(RoleEditor),
		map[string]any{"projectId": "proj-gamma", "purpose": "editor_style", "label": "http session"})
	if session.Status != http.StatusCreated {
		t.Fatalf("create session = %d %s", session.Status, session.Raw)
	}
	sessionID := session.JSON["session"].(map[string]any)["id"].(string)

	reference := doHTTPJSON(t, http.MethodPost, server.URL+"/api/v2/snapshots/reference", testHeaders(RoleEditor),
		map[string]any{"sessionId": sessionID})
	if reference.Status != http.StatusCreated {
		t.Fatalf("reference snapshot = %d %s", reference.Status, reference.Raw)
	}
	snapshotRecord := reference.JSON["snapshot"].(map[string]any)
	snapshotPath := filepath.Join(dir, snapshotRecord["path"].(string))
	if _, err := os.Stat(snapshotPath); err != nil {
		t.Fatalf("snapshot file not written at %s: %v", snapshotPath, err)
	}

	created := doHTTPJSON(t, http.MethodPost, server.URL+"/api/v2/candidates", testHeaders(RoleEditor),
		map[string]any{"projectId": "proj-gamma", "purpose": "editor_style", "key": "http_key", "value": "http_value"})
	if created.Status != http.StatusCreated {
		t.Fatalf("create candidate = %d %s", created.Status, created.Raw)
	}
	candidateID := created.JSON["candidate"].(map[string]any)["id"].(string)
	merged := doHTTPJSON(t, http.MethodPost,
		server.URL+"/api/v2/candidates/"+candidateID+"/merge", testHeaders(RoleEditor), map[string]any{})
	if merged.Status != http.StatusOK || merged.JSON["action"] != "merge" {
		t.Fatalf("merge = %d %s", merged.Status, merged.Raw)
	}

	viewerFailures := doHTTPJSON(t, http.MethodGet, server.URL+"/api/v2/failures", testHeaders(RoleViewer), nil)
	if viewerFailures.Status != http.StatusForbidden {
		t.Fatalf("viewer failures status = %d, want 403", viewerFailures.Status)
	}
	borrowDenied := doHTTPJSON(t, http.MethodPost, server.URL+"/api/v2/borrows", testHeaders(RoleEditor),
		map[string]any{"authorizationId": "auth-does-not-exist"})
	if borrowDenied.Status != http.StatusForbidden {
		t.Fatalf("missing borrow grant status = %d, want 403", borrowDenied.Status)
	}
	adminFailures := doHTTPJSON(t, http.MethodGet, server.URL+"/api/v2/failures?reason="+ReasonMissingAuthorization, testHeaders(RoleAdmin), nil)
	if adminFailures.Status != http.StatusOK || adminFailures.JSON["count"].(float64) < 1 {
		t.Fatalf("admin failures = %d %s", adminFailures.Status, adminFailures.Raw)
	}
}

func TestHTTPProjectDeleteRouteRecordsCascade(t *testing.T) {
	server, _ := newHTTPTestServer(t)
	headers := testHeaders(RoleAdmin)
	deleted := doHTTPJSON(t, http.MethodDelete, server.URL+"/api/v2/projects/proj-alpha", headers, nil)
	if deleted.Status != http.StatusOK {
		t.Fatalf("delete project = %d %s", deleted.Status, deleted.Raw)
	}
	result := deleted.JSON["result"].(map[string]any)
	if result["invalidatedCandidates"].(float64) != 2 || result["invalidatedMemories"].(float64) != 2 {
		t.Fatalf("cascade result = %#v", result)
	}
	project := doHTTPJSON(t, http.MethodGet, server.URL+"/api/v1/projects/proj-alpha", testHeaders(RoleViewer), nil)
	if project.Status != http.StatusOK || project.JSON["project"].(map[string]any)["status"] != StatusProjectDeleted {
		t.Fatalf("deleted project read = %d %s", project.Status, project.Raw)
	}
	sessionDenied := doHTTPJSON(t, http.MethodPost, server.URL+"/api/v1/sessions", headers,
		map[string]any{"projectId": "proj-alpha", "purpose": "editor_style"})
	if sessionDenied.Status != http.StatusConflict {
		t.Fatalf("session after delete = %d %s", sessionDenied.Status, sessionDenied.Raw)
	}
	postDelete := doHTTPJSON(t, http.MethodPost, server.URL+"/api/v1/projects/proj-beta/delete", headers,
		map[string]any{"reason": "beta archived via POST alias"})
	if postDelete.Status != http.StatusOK {
		t.Fatalf("POST delete alias = %d %s", postDelete.Status, postDelete.Raw)
	}
}

func TestHTTPAnonymousLocalDemoUsesSeededUserWithViewerPermissions(t *testing.T) {
	server, _ := newHTTPTestServer(t)
	board := doHTTPJSON(t, http.MethodGet, server.URL+"/api/v2/source-board?purpose=editor_style", nil, nil)
	if board.Status != http.StatusOK {
		t.Fatalf("anonymous board = %d %s", board.Status, board.Raw)
	}
	payload := board.JSON["board"].(map[string]any)
	if payload["userId"] != MockUserID || payload["conflictCount"].(float64) != 1 {
		t.Fatalf("anonymous demo board = %#v", payload)
	}
	merge := doHTTPJSON(t, http.MethodPost, server.URL+"/api/v2/candidates/cand-alpha-indent/merge", nil, map[string]any{})
	if merge.Status != http.StatusForbidden {
		t.Fatalf("anonymous merge status = %d, want 403: %s", merge.Status, merge.Raw)
	}
}
