package httpapi_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"schemamatrix/internal/app"
	"schemamatrix/internal/httpapi"
	"schemamatrix/internal/model"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	state, err := app.Load(filepath.Join("..", "..", "fixtures"))
	if err != nil {
		t.Fatalf("load service state: %v", err)
	}
	return httptest.NewServer(httpapi.New(state.Report, state.History).Handler())
}

func TestCompatibilityVersionReturnsRiskAndEvidence(t *testing.T) {
	server := newTestServer(t)
	defer server.Close()
	response, err := http.Get(server.URL + "/v1/compatibility/1.2.0")
	if err != nil {
		t.Fatalf("GET compatibility: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	var row model.MatrixVersion
	decode(t, response.Body, &row)
	if row.RiskLevel != "medium" || row.Status != "insufficient_samples" {
		t.Fatalf("unexpected version risk: %+v", row)
	}
	var hasHistory bool
	for _, evidence := range row.Evidence {
		if evidence.Kind == "local_mock_history" {
			hasHistory = true
		}
	}
	if !hasHistory {
		t.Fatal("version result must include local mock history evidence")
	}
}

func TestFailuresLocateBlockedClients(t *testing.T) {
	server := newTestServer(t)
	defer server.Close()
	response, err := http.Get(server.URL + "/v1/failures")
	if err != nil {
		t.Fatalf("GET failures: %v", err)
	}
	defer response.Body.Close()
	var result struct {
		FailedClients []struct {
			ClientID  string           `json:"client_id"`
			RiskLevel string           `json:"risk_level"`
			Evidence  []model.Evidence `json:"evidence"`
		} `json:"failed_clients"`
		BlockingClients []model.BlockingClient `json:"blocking_clients"`
	}
	decode(t, response.Body, &result)
	if len(result.FailedClients) != 2 {
		t.Fatalf("got %d failed clients, want 2", len(result.FailedClients))
	}
	if len(result.BlockingClients) != 2 {
		t.Fatalf("got %d blocking clients, want 2", len(result.BlockingClients))
	}
	for _, client := range result.FailedClients {
		if client.RiskLevel != "blocked" || len(client.Evidence) == 0 {
			t.Fatalf("client missing blocked risk evidence: %+v", client)
		}
	}
}

func TestHistoryEndpointServesLocalMockResponse(t *testing.T) {
	server := newTestServer(t)
	defer server.Close()
	response, err := http.Get(server.URL + "/v1/history/REQ-LEG-005")
	if err != nil {
		t.Fatalf("GET history: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	if response.Header.Get("X-Local-Mock-SHA256") == "" {
		t.Fatal("history response must carry local mock checksum evidence")
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("history body is not JSON: %v", err)
	}
	if payload["source"] != "local_mock_history" {
		t.Fatalf("unexpected history source: %v", payload["source"])
	}
}

func TestMappingsEndpoint(t *testing.T) {
	server := newTestServer(t)
	defer server.Close()
	response, err := http.Get(server.URL + "/v1/mappings")
	if err != nil {
		t.Fatalf("GET mappings: %v", err)
	}
	defer response.Body.Close()
	var result struct {
		MappingVersion string          `json:"mapping_version"`
		FieldMappings  []model.Mapping `json:"field_mappings"`
	}
	decode(t, response.Body, &result)
	if len(result.FieldMappings) != 15 || result.MappingVersion == "" {
		t.Fatalf("unexpected mappings response: %+v", result)
	}
}

func TestUnknownVersionReturnsNotFound(t *testing.T) {
	server := newTestServer(t)
	defer server.Close()
	response, err := http.Get(server.URL + "/v1/compatibility/9.9.9")
	if err != nil {
		t.Fatalf("GET unknown version: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", response.StatusCode)
	}
}

func decode(t *testing.T, reader io.Reader, dst any) {
	t.Helper()
	if err := json.NewDecoder(reader).Decode(dst); err != nil {
		t.Fatalf("decode response: %v", err)
	}
}
