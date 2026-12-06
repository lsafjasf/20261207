package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/lsafjasf/20261207/internal/httpapi"
	"github.com/lsafjasf/20261207/internal/service"
)

func newTestServer(t *testing.T) (*httptest.Server, *service.Service) {
	t.Helper()
	root := t.TempDir()
	svc, err := service.New(filepath.Join(root, "data"), filepath.Join(root, "shots"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(httpapi.New(svc).Handler())
	t.Cleanup(srv.Close)
	return srv, svc
}

func doJSON(t *testing.T, method, url string, body any) (int, map[string]any) {
	t.Helper()
	var rdr *bytes.Reader
	if body != nil {
		payload, _ := json.Marshal(body)
		rdr = bytes.NewReader(payload)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestHealthAndCharts(t *testing.T) {
	srv, _ := newTestServer(t)
	status, body := doJSON(t, "GET", srv.URL+"/api/health", nil)
	if status != 200 || body["ok"] != true {
		t.Fatalf("health status=%d body=%v", status, body)
	}
	status, body = doJSON(t, "GET", srv.URL+"/api/charts", nil)
	if status != 200 {
		t.Fatalf("charts status=%d", status)
	}
	charts, _ := body["charts"].([]any)
	if len(charts) != 7 {
		t.Fatalf("expected 7 mock charts, got %d", len(charts))
	}
}

func TestAnalyzeAndInterpretationFlow(t *testing.T) {
	srv, _ := newTestServer(t)
	status, body := doJSON(t, "POST", srv.URL+"/api/charts/bar-high/analyze", nil)
	if status != 200 {
		t.Fatalf("analyze status=%d body=%v", status, body)
	}
	rep, _ := body["report"].(map[string]any)
	summary, _ := rep["summary"].(map[string]any)
	if summary["readings_total"].(float64) != 8 || summary["confidence_high"].(float64) != 8 {
		t.Fatalf("unexpected summary %v", summary)
	}
	version, _ := body["version"].(map[string]any)
	vid, _ := version["id"].(string)

	status, body = doJSON(t, "POST", srv.URL+"/api/interpretations", map[string]any{
		"version_id": vid, "author": "api-test",
	})
	if status != 201 {
		t.Fatalf("create interpretation status=%d body=%v", status, body)
	}
	if body["status"] != "valid" {
		t.Fatalf("interpretation not valid: %v", body["status"])
	}

	status, body = doJSON(t, "GET", srv.URL+"/api/conclusions?chart_id=bar-quarterly", nil)
	if status != 200 {
		t.Fatalf("conclusions status=%d", status)
	}
	concs, _ := body["conclusions"].([]any)
	if len(concs) != 1 {
		t.Fatalf("expected 1 current conclusion, got %d", len(concs))
	}
}

func TestReplaceReturnsInvalidationAndOldVersionConflict(t *testing.T) {
	srv, _ := newTestServer(t)
	_, body := doJSON(t, "POST", srv.URL+"/api/charts/bar-high/analyze", nil)
	version := body["version"].(map[string]any)
	v1 := version["id"].(string)
	if code, _ := doJSON(t, "POST", srv.URL+"/api/interpretations", map[string]any{"version_id": v1}); code != 201 {
		t.Fatal("seed interpretation failed")
	}

	status, body := doJSON(t, "POST", srv.URL+"/api/charts/bar-quarterly/replace", map[string]any{"mock_id": "bar-v2"})
	if status != 200 {
		t.Fatalf("replace status=%d body=%v", status, body)
	}
	invalidated, _ := body["invalidated"].([]any)
	if len(invalidated) != 1 {
		t.Fatalf("expected 1 invalidated, got %d", len(invalidated))
	}

	// 旧版本写结论 -> 409。
	status, _ = doJSON(t, "POST", srv.URL+"/api/interpretations", map[string]any{"version_id": v1})
	if status != 409 {
		t.Fatalf("expected 409 for superseded version, got %d", status)
	}

	// 失败截图分析返回 200 且报告含 blocked 读数与失败详情。
	status, body = doJSON(t, "POST", srv.URL+"/api/charts/bar-broken/analyze", nil)
	if status != 200 {
		t.Fatalf("broken analyze status=%d", status)
	}
	rep := body["report"].(map[string]any)
	summary := rep["summary"].(map[string]any)
	if summary["readings_blocked"].(float64) != 8 {
		t.Fatalf("expected 8 blocked via API, summary=%v", summary)
	}
}

func TestCalibrationEndpointRejectsBadPoints(t *testing.T) {
	srv, _ := newTestServer(t)
	_, body := doJSON(t, "POST", srv.URL+"/api/charts/bar-high/analyze", nil)
	vid := body["version"].(map[string]any)["id"].(string)
	status, body := doJSON(t, "POST", srv.URL+"/api/calibrations", map[string]any{
		"version_id": vid, "operator": "api", "reason": "bad",
		"points": []map[string]float64{{"pixel": 1, "value": 0}, {"pixel": 2, "value": 100}, {"pixel": 3, "value": 20}},
	})
	if status != 422 {
		t.Fatalf("expected 422 rejected calibration, got %d body=%v", status, body)
	}
}

func TestUnknownMockReturnsBadRequest(t *testing.T) {
	srv, _ := newTestServer(t)
	status, _ := doJSON(t, "POST", srv.URL+"/api/charts/nope/analyze", nil)
	if status != 400 {
		t.Fatalf("expected 400 for unknown mock, got %d", status)
	}
}
