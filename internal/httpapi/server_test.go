package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"handoff-gateway/internal/domain"
	"handoff-gateway/internal/httpapi"
	"handoff-gateway/internal/mock"
	"handoff-gateway/internal/service"
	"handoff-gateway/internal/store"
)

type envelope struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func newTestServer(t *testing.T) (*httptest.Server, *service.Service) {
	t.Helper()
	dir := t.TempDir()
	clock := domain.NewFakeClock(time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC))
	repository, err := store.Open(dir, clock)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	svc := service.New(repository)
	if err := svc.SeedMockData(); err != nil {
		t.Fatalf("seed: %v", err)
	}
	server := httptest.NewServer(httpapi.New(svc).Handler())
	t.Cleanup(server.Close)
	return server, svc
}

func doRequest(t *testing.T, client *http.Client, method, url string, body any, headers map[string]string) (int, envelope) {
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
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("do request %s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	var env envelope
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &env); err != nil {
			t.Fatalf("unmarshal envelope %q: %v", string(raw), err)
		}
	}
	return resp.StatusCode, env
}

func decodeData[T any](t *testing.T, env envelope) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(env.Data, &value); err != nil {
		t.Fatalf("decode data: %v; raw=%s", err, string(env.Data))
	}
	return value
}

func testClient() *http.Client {
	return &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: nil}}
}

func TestHTTPEndToEndHandoffRecallAndMockScenario(t *testing.T) {
	t.Parallel()
	server, _ := newTestServer(t)
	client := testClient()
	managerHeaders := map[string]string{"X-Actor-ID": service.SeedManager, "X-Actor-Role": domain.RoleManager}

	status, env := doRequest(t, client, http.MethodGet, server.URL+"/healthz", nil, nil)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("health status=%d env=%+v", status, env)
	}

	previewBody := map[string]any{
		"actor":           domain.Actor{ID: service.SeedManager, Role: domain.RoleManager},
		"taskId":          service.SeedTaskPrimary,
		"sourceAgentId":   service.SeedAgentOld,
		"targetAgentId":   service.SeedAgentNew,
		"leaseTtlSeconds": 1800,
	}
	status, env = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/handoffs/preview", previewBody, nil)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("preview status=%d env=%+v", status, env)
	}
	preview := decodeData[service.PreviewResult](t, env)
	if preview.EligibleCount != 4 {
		t.Fatalf("preview eligible=%d", preview.EligibleCount)
	}

	status, env = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/handoffs", previewBody, nil)
	if status != http.StatusCreated || !env.OK {
		t.Fatalf("create status=%d env=%+v", status, env)
	}
	handoff := decodeData[domain.Handoff](t, env)
	if handoff.RunNumber != 3 || len(handoff.Checklist) != 4 {
		t.Fatalf("created handoff unexpected: run=%d items=%d", handoff.RunNumber, len(handoff.Checklist))
	}

	for _, item := range handoff.Checklist {
		url := server.URL + "/api/v1/handoffs/" + handoff.ID + "/items/" + item.ID + "/confirm"
		status, env = doRequest(t, client, http.MethodPost, url, map[string]any{
			"actor": domain.Actor{ID: service.SeedManager, Role: domain.RoleManager},
			"note":  "http item confirmation",
		}, nil)
		if status != http.StatusOK || !env.OK {
			t.Fatalf("confirm %s status=%d env=%+v", item.ID, status, env)
		}
		handoff = decodeData[domain.Handoff](t, env)
	}
	if handoff.Status != domain.HandoffReady {
		t.Fatalf("after confirms status=%s", handoff.Status)
	}

	status, env = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/handoffs/"+handoff.ID+"/activate",
		map[string]any{"actor": domain.Actor{ID: service.SeedManager, Role: domain.RoleManager}}, nil)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("activate status=%d env=%+v", status, env)
	}
	handoff = decodeData[domain.Handoff](t, env)
	if handoff.Status != domain.HandoffSucceeded {
		t.Fatalf("activated status=%s", handoff.Status)
	}

	first := handoff.Checklist[0]
	recallBody := map[string]any{
		"actor":     domain.Actor{ID: service.SeedAgentNew, Role: domain.RoleAgent},
		"memoryId":  first.MemoryID,
		"grantId":   first.GrantID,
		"leaseId":   handoff.LeaseID,
		"handoffId": handoff.ID,
		"runNumber": handoff.RunNumber,
	}
	status, env = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/recall", recallBody, nil)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("authorized recall status=%d env=%+v", status, env)
	}
	recall := decodeData[service.RecallResult](t, env)
	if recall.Memory.ID != first.MemoryID || recall.SnapshotID == "" {
		t.Fatalf("recall result anchors wrong: %+v", recall)
	}

	rogueBody := map[string]any{
		"actor":    domain.Actor{ID: service.SeedAgentRogue, Role: domain.RoleAgent},
		"memoryId": first.MemoryID,
		"grantId":  first.GrantID,
	}
	status, env = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/recall", rogueBody, nil)
	if status != http.StatusForbidden || env.OK || env.Error == nil || env.Error.Code != "permission_denied" {
		t.Fatalf("rogue recall status=%d env=%+v", status, env)
	}

	status, env = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/reconcile", nil, managerHeaders)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("reconcile status=%d env=%+v", status, env)
	}
	report := decodeData[domain.ReconcileReport](t, env)
	if !report.OK {
		t.Fatalf("http reconcile mismatches: %v", report.Mismatches)
	}

	status, env = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/mock/scenario", map[string]any{}, nil)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("mock scenario endpoint status=%d env=%+v", status, env)
	}
	mockReport := decodeData[mock.Report](t, env)
	if !mockReport.OK || len(mockReport.Cases) < 10 {
		t.Fatalf("http mock report ok=%v cases=%d", mockReport.OK, len(mockReport.Cases))
	}
}

func TestHTTPHeaderActorFallbackAndNotFound(t *testing.T) {
	t.Parallel()
	server, _ := newTestServer(t)
	client := testClient()
	headers := map[string]string{
		"X-Actor-ID":   service.SeedManager,
		"X-Actor-Role": domain.RoleManager,
	}
	status, env := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/handoffs/missing", nil, headers)
	if status != http.StatusNotFound || env.Error == nil || env.Error.Code != "not_found" {
		t.Fatalf("missing handoff status=%d env=%+v", status, env)
	}

	status, env = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/handoffs", map[string]any{
		"taskId":        service.SeedTaskPrimary,
		"sourceAgentId": service.SeedAgentOld,
		"targetAgentId": service.SeedAgentNew,
	}, headers)
	if status != http.StatusCreated {
		t.Fatalf("create with header actor status=%d env=%+v", status, env)
	}
}
