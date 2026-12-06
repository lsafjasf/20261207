package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"rendercheck/internal/rendercheck"
)

func testServer(t *testing.T) (*httptest.Server, *rendercheck.Engine) {
	t.Helper()
	engine, err := rendercheck.NewEngine(t.TempDir())
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	server := httptest.NewServer(New(engine, nil))
	t.Cleanup(server.Close)
	return server, engine
}

func TestHTTPOfflineRunDashboardAndScreenshot(t *testing.T) {
	server, _ := testServer(t)

	body := []byte(`{
		"deviceId":"mobile-1",
		"caller":"mobile-reporter",
		"observations":[
			{"componentId":"hero-banner"},
			{"componentId":"product-grid"},
			{"componentId":"footer"}
		]
	}`)
	response := postJSON(t, server.URL+"/api/v1/runs", body)
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("create run status = %d, body = %s", response.StatusCode, readBody(t, response))
	}
	var created rendercheck.RunOutcome
	decodeResponse(t, response, &created)
	if created.Run.Status != rendercheck.RunPendingMerge {
		t.Fatalf("run status = %q", created.Run.Status)
	}

	syncedResponse := postJSON(t, server.URL+"/api/v1/devices/mobile-1/sync", []byte(`{"caller":"sync-operator"}`))
	if syncedResponse.StatusCode != http.StatusOK {
		t.Fatalf("sync status = %d, body = %s", syncedResponse.StatusCode, readBody(t, syncedResponse))
	}
	var synced rendercheck.SyncOutcome
	decodeResponse(t, syncedResponse, &synced)
	if len(synced.Results) != 3 {
		t.Fatalf("results = %d, want 3", len(synced.Results))
	}

	dashboard := get(t, server.URL+"/")
	dashboardBody := readBody(t, dashboard)
	if !strings.Contains(string(dashboardBody), "Rendering differences") {
		t.Fatalf("dashboard did not render differences")
	}
	if !strings.Contains(string(dashboardBody), "mobile-reporter") {
		t.Fatalf("dashboard lost the run caller")
	}

	desktop := get(t, server.URL+"/mock/desktop?component=hero-banner")
	if !strings.Contains(string(readBody(t, desktop)), "Desktop Chrome") {
		t.Fatalf("desktop mock missing device sample")
	}
	mobile := get(t, server.URL+"/mock/mobile?component=product-grid")
	if !strings.Contains(string(readBody(t, mobile)), "Mobile Safari") {
		t.Fatalf("mobile mock missing device sample")
	}

	snapshotResponse := get(t, server.URL+"/api/v1/snapshots")
	var snapshots []rendercheck.SnapshotSummary
	decodeResponse(t, snapshotResponse, &snapshots)
	if len(snapshots) != 3 {
		t.Fatalf("snapshots = %d, want 3", len(snapshots))
	}
	imageResponse := get(t, server.URL+snapshots[0].IssueScreenshot)
	if imageResponse.StatusCode != http.StatusOK {
		t.Fatalf("screenshot status = %d", imageResponse.StatusCode)
	}
	if contentType := imageResponse.Header.Get("Content-Type"); contentType != "image/png" {
		t.Fatalf("screenshot content type = %q", contentType)
	}
	if image := readBody(t, imageResponse); !bytes.HasPrefix(image, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("screenshot is not a PNG image")
	}
}

func postJSON(t *testing.T, target string, body []byte) *http.Response {
	t.Helper()
	response, err := http.Post(target, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("POST %s: %v", target, err)
	}
	return response
}

func get(t *testing.T, target string) *http.Response {
	t.Helper()
	response, err := http.Get(target)
	if err != nil {
		t.Fatalf("GET %s: %v", target, err)
	}
	return response
}

func decodeResponse(t *testing.T, response *http.Response, target any) {
	t.Helper()
	defer response.Body.Close()
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		t.Fatalf("decode response: %v", err)
	}
}

func readBody(t *testing.T, response *http.Response) []byte {
	t.Helper()
	defer response.Body.Close()
	var buffer bytes.Buffer
	if _, err := buffer.ReadFrom(response.Body); err != nil {
		t.Fatalf("read body: %v", err)
	}
	return buffer.Bytes()
}
