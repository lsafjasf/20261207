package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	prefexplain "prefexplain"
	"prefexplain/internal/domain"
	"prefexplain/internal/httpapi"
	"prefexplain/internal/service"
)

func newTestServer(t *testing.T) (*httptest.Server, *service.Service, string) {
	t.Helper()
	root := t.TempDir()
	svc := service.New(root)
	svc.SetClock(func() time.Time {
		return time.Date(2026, 12, 6, 17, 32, 18, 0, time.UTC)
	})
	if err := svc.LoadMock(prefexplain.MockRankerJSON); err != nil {
		t.Fatalf("load mock: %v", err)
	}
	server := httptest.NewServer(httpapi.New(svc).Handler())
	t.Cleanup(server.Close)
	return server, svc, root
}

func getJSON(t *testing.T, server *httptest.Server, path string, payload any) int {
	t.Helper()
	resp, err := http.Get(server.URL + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	if payload != nil {
		if err := json.NewDecoder(resp.Body).Decode(payload); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
	}
	return resp.StatusCode
}

func TestHealthAndResultsWithExplanations(t *testing.T) {
	server, _, _ := newTestServer(t)
	var health map[string]string
	if code := getJSON(t, server, "/healthz", &health); code != 200 || health["status"] != "ok" {
		t.Fatalf("health code=%d body=%v", code, health)
	}

	var result domain.Result
	if code := getJSON(t, server, "/api/v1/tenants/t-demo/results", &result); code != 200 {
		t.Fatalf("results status=%d", code)
	}
	if result.Engine != "mock-rule-ranker/v1" || len(result.Items) != 12 {
		t.Fatalf("unexpected result engine=%s items=%d", result.Engine, len(result.Items))
	}
	if result.Anomalies.Count != 4 {
		t.Fatalf("anomalies=%d, want 4", result.Anomalies.Count)
	}
	first := result.Items[0]
	if first.Candidate.ID != "cand-lakeside-walk" || first.Rank != 1 {
		t.Fatalf("top item = %s#%d", first.Candidate.ID, first.Rank)
	}
	sawRedactedSensitive := false
	for _, item := range result.Items {
		for _, factor := range item.Explanations {
			if factor.FactorType == domain.FactorSensitiveApplied {
				sawRedactedSensitive = true
				if !factor.Redacted {
					t.Errorf("sensitive factor %s not redacted", factor.PreferenceID)
				}
			}
		}
	}
	if !sawRedactedSensitive {
		t.Error("no sensitive factor present in response")
	}

	resp, err := http.Get(server.URL + "/api/v1/tenants/t-demo/results")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 1<<20)
	n, _ := resp.Body.Read(buf)
	body := string(buf[:n])
	for _, forbidden := range []string{"pref-b-art", "SECRET-TENANT-B-0032-BETA", "SECRET-HEALTH-0032-ALPHA"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("HTTP results leak %q", forbidden)
		}
	}
}

func TestDisableDeleteFlowOverHTTP(t *testing.T) {
	server, _, _ := newTestServer(t)

	var disableReport domain.ActionReport
	req, _ := http.NewRequest(http.MethodPost,
		server.URL+"/api/v1/tenants/t-demo/preferences/pref-hike/disable", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("disable status=%d", resp.StatusCode)
	}
	_ = json.NewDecoder(resp.Body).Decode(&disableReport)
	resp.Body.Close()
	if disableReport.MemoryRevision != 2 || disableReport.ChangedCount != 12 {
		t.Fatalf("disable report = rev %d changed %d", disableReport.MemoryRevision, disableReport.ChangedCount)
	}

	var snapshots struct {
		TenantID string   `json:"tenant_id"`
		Files    []string `json:"files"`
	}
	if code := getJSON(t, server, "/api/v1/tenants/t-demo/snapshots", &snapshots); code != 200 {
		t.Fatalf("list snapshots status=%d", code)
	}
	if len(snapshots.Files) != 1 || !strings.HasPrefix(snapshots.Files[0], "snap-") {
		t.Fatalf("snapshot files = %v", snapshots.Files)
	}

	deleteReq, _ := http.NewRequest(http.MethodDelete,
		server.URL+"/api/v1/tenants/t-demo/preferences/pref-health", nil)
	deleteResp, err := http.DefaultClient.Do(deleteReq)
	if err != nil {
		t.Fatal(err)
	}
	var deleteReport domain.ActionReport
	if deleteResp.StatusCode != 200 {
		t.Fatalf("delete status=%d", deleteResp.StatusCode)
	}
	_ = json.NewDecoder(deleteResp.Body).Decode(&deleteReport)
	deleteResp.Body.Close()
	if len(deleteReport.InvalidatedReasons) != 2 {
		t.Fatalf("invalidated reasons over HTTP = %d", len(deleteReport.InvalidatedReasons))
	}

	var reasons struct {
		Reasons []domain.Reason `json:"reasons"`
	}
	if code := getJSON(t, server, "/api/v1/tenants/t-demo/reasons?status=invalidated", &reasons); code != 200 {
		t.Fatalf("reasons status=%d", code)
	}
	if len(reasons.Reasons) != 2 {
		t.Fatalf("invalidated reasons list = %d, want 2", len(reasons.Reasons))
	}

	var tbPrefs struct {
		Preferences []domain.Preference `json:"preferences"`
	}
	if code := getJSON(t, server, "/api/v1/tenants/t-b/preferences", &tbPrefs); code != 200 {
		t.Fatalf("tenant B prefs status=%d", code)
	}
	ids := map[string]bool{}
	for _, pref := range tbPrefs.Preferences {
		ids[pref.ID] = true
	}
	if !ids["pref-b-art"] || !ids["pref-b-secret"] {
		t.Fatalf("tenant B ids = %v", ids)
	}
}

func TestNotFoundAndConflictOverHTTP(t *testing.T) {
	server, _, _ := newTestServer(t)
	var apiErr domain.APIError
	code := getJSON(t, server, "/api/v1/tenants/nope/results", &apiErr)
	if code != 404 || apiErr.Code != "tenant_not_found" {
		t.Fatalf("unknown tenant code=%d err=%+v", code, apiErr)
	}

	post := func(path string) int {
		req, _ := http.NewRequest(http.MethodPost, server.URL+path, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}
	if code := post("/api/v1/tenants/t-demo/preferences/pref-hike/disable"); code != 200 {
		t.Fatalf("first disable = %d", code)
	}
	if code := post("/api/v1/tenants/t-demo/preferences/pref-hike/disable"); code != 409 {
		t.Fatalf("second disable = %d, want 409", code)
	}
}
