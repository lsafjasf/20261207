package httpapi_test

import (
	"net/http"
	"testing"

	"redaction-gateway/internal/domain"
	"redaction-gateway/internal/imaging"
)

func TestHTTPBlockedRedactionReturnsConflictLikeGate(t *testing.T) {
	t.Parallel()

	server, _, _ := newHTTPTestServer(t)
	client := server.Client()
	fixture, err := imaging.NewPersonalOnlyFixturePNG()
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	caseID := uploadCase(t, server, fixture, string(domain.PurposeModelTraining), "http-admin", string(domain.RoleAdmin))

	actor := map[string]any{"actor": domain.Actor{ID: "http-admin", Role: domain.RoleAdmin}}
	response, data := jsonRequest(t, client, http.MethodPost, server.URL+"/v1/cases/"+caseID+"/detect", actor)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("detect status=%d body=%s", response.StatusCode, data)
	}
	response, data = jsonRequest(t, client, http.MethodPost, server.URL+"/v1/cases/"+caseID+"/review/confirm", actor)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("confirm status=%d body=%s", response.StatusCode, data)
	}

	response, data = jsonRequest(t, client, http.MethodPost, server.URL+"/v1/cases/"+caseID+"/redact", actor)
	if response.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("redact status=%d body=%s, want 422", response.StatusCode, data)
	}

	response, data = jsonRequest(t, client, http.MethodPost, server.URL+"/v1/cases/"+caseID+"/model-calls", actor)
	if response.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("model call status=%d body=%s, want 422", response.StatusCode, data)
	}

	viewer := map[string]any{"actor": domain.Actor{ID: "http-viewer", Role: domain.RoleViewer}}
	response, data = jsonRequest(t, client, http.MethodPost, server.URL+"/v1/policies/rollback", viewer)
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("viewer rollback status=%d body=%s, want 403", response.StatusCode, data)
	}

	response, data = jsonRequest(t, client, http.MethodPost, server.URL+"/v1/cases/"+caseID+"/original-access",
		map[string]any{"actor": domain.Actor{ID: "http-viewer", Role: domain.RoleViewer}, "reason": "not allowed"})
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("viewer original access status=%d body=%s, want 403", response.StatusCode, data)
	}
}

func TestHTTPNotFoundAndInvalidJSON(t *testing.T) {
	t.Parallel()

	server, _, _ := newHTTPTestServer(t)
	client := server.Client()
	response, data := jsonRequest(t, client, http.MethodGet, server.URL+"/v1/cases/case-missing", nil)
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("missing case status=%d body=%s", response.StatusCode, data)
	}
	response, data = jsonRequest(t, client, http.MethodPost, server.URL+"/v1/cases/case-missing/detect",
		map[string]any{"actor": domain.Actor{ID: "admin", Role: domain.RoleAdmin}})
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("detect missing case status=%d body=%s", response.StatusCode, data)
	}
}
