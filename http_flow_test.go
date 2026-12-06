package main

import (
	"net/http"
	"testing"
)

func TestHTTPCrossProjectBorrowRejectSnapshotAndAuditFlow(t *testing.T) {
	server, _ := newHTTPTestServer(t)
	adminHeaders := testHeaders(RoleAdmin)
	editorHeaders := testHeaders(RoleEditor)

	root := doHTTPJSON(t, http.MethodGet, server.URL+"/", nil, nil)
	if root.Status != http.StatusOK || root.JSON["service"] != ServiceName {
		t.Fatalf("root = %d %s", root.Status, root.Raw)
	}
	missing := doHTTPJSON(t, http.MethodGet, server.URL+"/api/v2/does-not-exist", nil, nil)
	if missing.Status != http.StatusNotFound {
		t.Fatalf("unknown route status = %d, want 404", missing.Status)
	}
	scenarios := doHTTPJSON(t, http.MethodGet, server.URL+"/api/v2/mock/scenarios", nil, nil)
	if scenarios.Status != http.StatusOK || len(scenarios.JSON["scenarios"].([]any)) != 1 {
		t.Fatalf("scenarios = %d %s", scenarios.Status, scenarios.Raw)
	}
	projects := doHTTPJSON(t, http.MethodGet, server.URL+"/api/v2/projects", adminHeaders, nil)
	if projects.Status != http.StatusOK || projects.JSON["count"].(float64) != 3 {
		t.Fatalf("projects = %d %s", projects.Status, projects.Raw)
	}

	session := doHTTPJSON(t, http.MethodPost, server.URL+"/api/v1/sessions", editorHeaders,
		map[string]any{"projectId": "proj-gamma", "purpose": "editor_style"})
	if session.Status != http.StatusCreated {
		t.Fatalf("session = %d %s", session.Status, session.Raw)
	}
	sessionID := session.JSON["session"].(map[string]any)["id"].(string)

	auth := doHTTPJSON(t, http.MethodPost, server.URL+"/api/v2/cross-project-authorizations", adminHeaders, map[string]any{
		"sourceProjectId": "proj-alpha", "targetProjectId": "proj-gamma", "purpose": "editor_style",
		"memoryId": "mem-alpha-indent", "confirmed": true, "ttlHours": 24,
		"consentText": "HTTP explicit consent for cross-project preference borrowing.",
	})
	if auth.Status != http.StatusCreated {
		t.Fatalf("create authorization = %d %s", auth.Status, auth.Raw)
	}
	authID := auth.JSON["authorization"].(map[string]any)["id"].(string)
	authList := doHTTPJSON(t, http.MethodGet, server.URL+"/api/v1/cross-project-authorizations", testHeaders(RoleViewer), nil)
	if authList.Status != http.StatusOK || authList.JSON["count"].(float64) < 1 {
		t.Fatalf("authorization list = %d %s", authList.Status, authList.Raw)
	}

	borrow := doHTTPJSON(t, http.MethodPost, server.URL+"/api/v2/borrows", editorHeaders, map[string]any{"authorizationId": authID})
	if borrow.Status != http.StatusCreated || borrow.JSON["created"].(float64) != 1 {
		t.Fatalf("borrow = %d %s", borrow.Status, borrow.Raw)
	}
	gammaPrefs := doHTTPJSON(t, http.MethodGet, server.URL+"/api/v1/sessions/"+sessionID+"/preferences", editorHeaders, nil)
	if gammaPrefs.Status != http.StatusOK || gammaPrefs.JSON["count"].(float64) != 1 {
		t.Fatalf("gamma preferences = %d %s", gammaPrefs.Status, gammaPrefs.Raw)
	}
	borrowList := doHTTPJSON(t, http.MethodGet, server.URL+"/api/v2/borrows", editorHeaders, nil)
	if borrowList.Status != http.StatusOK || borrowList.JSON["count"].(float64) != 1 {
		t.Fatalf("borrow list = %d %s", borrowList.Status, borrowList.Raw)
	}

	rejectCandidate := doHTTPJSON(t, http.MethodPost, server.URL+"/api/v1/candidates", editorHeaders, map[string]any{
		"projectId": "proj-gamma", "purpose": "editor_style", "key": "reject_http_key", "value": "never",
	})
	if rejectCandidate.Status != http.StatusCreated {
		t.Fatalf("create reject candidate = %d %s", rejectCandidate.Status, rejectCandidate.Raw)
	}
	rejectID := rejectCandidate.JSON["candidate"].(map[string]any)["id"].(string)
	reject := doHTTPJSON(t, http.MethodPost, server.URL+"/api/v1/candidates/"+rejectID+"/reject", editorHeaders,
		map[string]any{"reason": "HTTP rejection test"})
	if reject.Status != http.StatusOK {
		t.Fatalf("reject = %d %s", reject.Status, reject.Raw)
	}
	rejectSnapshotID := reject.JSON["snapshot"].(map[string]any)["id"].(string)
	snapshotDetail := doHTTPJSON(t, http.MethodGet, server.URL+"/api/v2/snapshots/"+rejectSnapshotID, editorHeaders, nil)
	if snapshotDetail.Status != http.StatusOK || snapshotDetail.JSON["content"].(map[string]any)["kind"] != SnapshotKindReject {
		t.Fatalf("snapshot detail = %d %s", snapshotDetail.Status, snapshotDetail.Raw)
	}
	snapshotList := doHTTPJSON(t, http.MethodGet, server.URL+"/api/v2/snapshots", editorHeaders, nil)
	if snapshotList.Status != http.StatusOK || snapshotList.JSON["count"].(float64) < 3 {
		t.Fatalf("snapshot list = %d %s", snapshotList.Status, snapshotList.Raw)
	}

	auditViewer := doHTTPJSON(t, http.MethodGet, server.URL+"/api/v2/audit", testHeaders(RoleViewer), nil)
	if auditViewer.Status != http.StatusForbidden {
		t.Fatalf("viewer audit status = %d, want 403", auditViewer.Status)
	}
	auditAdmin := doHTTPJSON(t, http.MethodGet, server.URL+"/api/v2/audit", map[string]string{"Authorization": "Bearer token-admin"}, nil)
	if auditAdmin.Status != http.StatusOK || auditAdmin.JSON["count"].(float64) == 0 {
		t.Fatalf("bearer admin audit = %d %s", auditAdmin.Status, auditAdmin.Raw)
	}
}
