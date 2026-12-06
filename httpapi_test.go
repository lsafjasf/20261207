package memoryexport

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPExportImportRoundTrip(t *testing.T) {
	service := NewService()
	if err := service.SeedMock(MockTenantID); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(NewHandler(service))
	defer server.Close()

	exportBody := map[string]any{
		"tenant_id":     MockTenantID,
		"actor_id":      "admin-http",
		"role":          RoleAdmin,
		"purpose":       MockPurpose,
		"resources":     []ResourceKind{ResourceMemories, ResourceValidationRuns, ResourceTombstones, ResourceAuthorizations},
		"memory_scopes": []Scope{ScopePrivate, ScopeTeam, ScopeTenant},
	}
	payload, _ := json.Marshal(exportBody)
	response, err := http.Post(server.URL+"/v1/exports", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("create export status = %d: %s", response.StatusCode, readResponse(t, response))
	}
	var created struct {
		PackageID string   `json:"package_id"`
		Manifest  Manifest `json:"manifest"`
	}
	if err := json.NewDecoder(response.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if created.PackageID == "" || len(created.Manifest.Files) == 0 {
		t.Fatalf("unexpected export response: %+v", created)
	}

	request, _ := http.NewRequest(http.MethodGet, server.URL+"/v1/exports/"+created.PackageID, nil)
	request.Header.Set("X-Tenant-ID", MockTenantID)
	download, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer download.Body.Close()
	if download.StatusCode != http.StatusOK {
		t.Fatalf("download status = %d: %s", download.StatusCode, readResponse(t, download))
	}
	packageBytes, err := io.ReadAll(download.Body)
	if err != nil {
		t.Fatal(err)
	}
	files := unzipPackage(t, packageBytes)
	if _, ok := files["manifest.json"]; !ok {
		t.Fatal("downloaded package is missing manifest.json")
	}

	importBody := map[string]any{
		"tenant_id":      MockTenantID,
		"actor_id":       "admin-http",
		"role":           RoleAdmin,
		"purpose":        MockPurpose,
		"package_base64": base64.StdEncoding.EncodeToString(packageBytes),
	}
	importPayload, _ := json.Marshal(importBody)
	importResponse, err := http.Post(server.URL+"/v1/imports", "application/json", bytes.NewReader(importPayload))
	if err != nil {
		t.Fatal(err)
	}
	defer importResponse.Body.Close()
	if importResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create import status = %d: %s", importResponse.StatusCode, readResponse(t, importResponse))
	}
	var imported struct {
		Job *ImportJob `json:"job"`
	}
	if err := json.NewDecoder(importResponse.Body).Decode(&imported); err != nil {
		t.Fatal(err)
	}
	if imported.Job == nil || imported.Job.Status != ImportStatusCompleted {
		t.Fatalf("unexpected import result: %+v", imported.Job)
	}

	jobResponse, err := http.Get(server.URL + "/v1/imports/" + imported.Job.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer jobResponse.Body.Close()
	if jobResponse.StatusCode != http.StatusOK {
		t.Fatalf("get import status = %d", jobResponse.StatusCode)
	}

	conflictResponse, err := http.Get(server.URL + "/v1/imports/" + imported.Job.ID + "/conflicts")
	if err != nil {
		t.Fatal(err)
	}
	defer conflictResponse.Body.Close()
	if conflictResponse.StatusCode != http.StatusOK {
		t.Fatalf("get conflicts status = %d", conflictResponse.StatusCode)
	}
}

func readResponse(t *testing.T, response *http.Response) string {
	t.Helper()
	payload, _ := io.ReadAll(response.Body)
	return string(payload)
}
