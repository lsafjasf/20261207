package httpapi_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"memoryreview/internal/domain"
	"memoryreview/internal/service"
)

func TestHTTPRejectionQuarantineVerification(t *testing.T) {
	server, _ := newHTTP(t)
	code, env := request(t, server.Client(), http.MethodPost, server.URL+"/api/v1/candidates",
		submitBody("temporary_health_note", "Health note with uncertain source"))
	if code != http.StatusCreated {
		t.Fatalf("submit: code=%d body=%+v", code, env)
	}
	var candidate service.ReviewItem
	if err := json.Unmarshal(env.Data, &candidate); err != nil {
		t.Fatal(err)
	}

	code, env = request(t, server.Client(), http.MethodPost,
		server.URL+"/v1/reviews/"+candidate.ID+"/reject", map[string]any{
			"reviewer_id": "reject-reviewer",
			"comment":     "source cannot be trusted",
		})
	if code != http.StatusOK || env.Status != "rejected" {
		t.Fatalf("reject: code=%d body=%+v", code, env)
	}
	var decision struct {
		Quarantined []domain.Quarantine `json:"quarantined"`
	}
	if err := json.Unmarshal(env.Data, &decision); err != nil {
		t.Fatal(err)
	}
	if len(decision.Quarantined) != 1 {
		t.Fatalf("expected rejected preference in quarantine: %+v", decision)
	}
	quarantine := decision.Quarantined[0]
	if quarantine.Source.Kind == "" || quarantine.Purpose == "" ||
		len(quarantine.DiffScope.ChangedFields) == 0 {
		t.Fatalf("quarantine lost source, purpose or diff scope: %+v", quarantine)
	}

	code, env = request(t, server.Client(), http.MethodGet,
		server.URL+"/api/v1/quarantine?status=needs_verification", nil)
	if code != http.StatusOK {
		t.Fatalf("list quarantine: code=%d body=%+v", code, env)
	}
	var quarantineList struct {
		Count       int                 `json:"count"`
		Quarantines []domain.Quarantine `json:"quarantines"`
	}
	if err := json.Unmarshal(env.Data, &quarantineList); err != nil {
		t.Fatal(err)
	}
	if quarantineList.Count != 1 || quarantineList.Quarantines[0].ID != quarantine.ID {
		t.Fatalf("quarantine list mismatch: %+v", quarantineList)
	}

	code, env = request(t, server.Client(), http.MethodPost,
		server.URL+"/api/v1/quarantine/"+quarantine.ID+"/verify", map[string]any{
			"reviewer_id":     "verifier",
			"source_verified": true,
			"diff_verified":   true,
			"note":            "source and bounded diff checked",
		})
	if code != http.StatusOK || env.Status != "verification_recorded" {
		t.Fatalf("verify quarantine: code=%d body=%+v", code, env)
	}
	var verified domain.Quarantine
	if err := json.Unmarshal(env.Data, &verified); err != nil {
		t.Fatal(err)
	}
	if verified.Status != domain.QuarantineVerified || !verified.SourceVerified || !verified.DiffVerified {
		t.Fatalf("quarantine not fully verified: %+v", verified)
	}

	code, env = request(t, server.Client(), http.MethodGet,
		server.URL+"/api/v1/quarantine/"+quarantine.ID, nil)
	if code != http.StatusOK {
		t.Fatalf("get quarantine: code=%d body=%+v", code, env)
	}
}

func TestHTTPMockAndValidationErrors(t *testing.T) {
	server, _ := newHTTP(t)
	code, env := request(t, server.Client(), http.MethodGet,
		server.URL+"/api/v1/mock/preferences", nil)
	if code != http.StatusOK {
		t.Fatalf("mock list: code=%d body=%+v", code, env)
	}
	var mockList struct {
		Count int `json:"count"`
	}
	if err := json.Unmarshal(env.Data, &mockList); err != nil || mockList.Count != 2 {
		t.Fatalf("unexpected mock list: %+v, %v", mockList, err)
	}

	code, env = request(t, server.Client(), http.MethodPost, server.URL+"/v1/mock/ingest", map[string]any{})
	if code != http.StatusCreated {
		t.Fatalf("mock ingest: code=%d body=%+v", code, env)
	}
	var mockItem service.ReviewItem
	if err := json.Unmarshal(env.Data, &mockItem); err != nil {
		t.Fatal(err)
	}
	if !mockItem.Ambiguous || mockItem.Source.Ref == "" || mockItem.Purpose == "" {
		t.Fatalf("mock item lost fuzzy/provenance metadata: %+v", mockItem)
	}

	code, env = request(t, server.Client(), http.MethodPost, server.URL+"/api/v1/candidates",
		map[string]any{"user_id": "user-http", "memory_key": "bad", "content": "bad"})
	if code != http.StatusBadRequest || env.Status != "invalid" {
		t.Fatalf("missing provenance should be invalid: code=%d body=%+v", code, env)
	}

	code, env = request(t, server.Client(), http.MethodPost,
		server.URL+"/api/v1/reviews/"+mockItem.ID+"/decision", map[string]any{
			"decision": "approve",
			"comment":  "missing reviewer",
		})
	if code != http.StatusBadRequest || env.Status != "invalid" {
		t.Fatalf("missing reviewer should be invalid: code=%d body=%+v", code, env)
	}

	code, env = request(t, server.Client(), http.MethodGet,
		server.URL+"/api/v1/reviews/not-there", nil)
	if code != http.StatusNotFound || env.Status != "not_found" {
		t.Fatalf("unknown review should be 404: code=%d body=%+v", code, env)
	}

	code, env = request(t, server.Client(), http.MethodGet, server.URL+"/healthz", nil)
	if code != http.StatusOK || env.ServiceVersion != service.ServiceVersion {
		t.Fatalf("health: code=%d body=%+v", code, env)
	}
}
