package pdfremap_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"pdfremap"
	"pdfremap/mock"
)

func TestHTTPV1Flow(t *testing.T) {
	service := pdfremap.NewService(filepath.Join(t.TempDir(), "reviews.json"))
	for _, version := range mock.Versions() {
		if err := service.PutVersion(version); err != nil {
			t.Fatalf("PutVersion: %v", err)
		}
	}
	server := httptest.NewServer(pdfremap.NewHTTPHandler(service))
	defer server.Close()

	response, err := http.Post(server.URL+"/v1/documents/"+mock.DocID+"/compare/v1-base/v4-delete", "application/json", nil)
	if err != nil {
		t.Fatalf("compare request: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("compare status = %d", response.StatusCode)
	}
	var report pdfremap.MappingReport
	if err := json.NewDecoder(response.Body).Decode(&report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if len(report.ReviewEntries) != 2 {
		t.Fatalf("review entries = %d, want 2", len(report.ReviewEntries))
	}

	reviewID := report.ReviewEntries[0].ReviewID
	payload, _ := json.Marshal(map[string]string{"decision": "approved", "note": "manual keep"})
	confirmResponse, err := http.Post(
		server.URL+"/v1/reviews/"+reviewID+"/confirm",
		"application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("confirm request: %v", err)
	}
	defer confirmResponse.Body.Close()
	if confirmResponse.StatusCode != http.StatusOK {
		t.Fatalf("confirm status = %d", confirmResponse.StatusCode)
	}

	listResponse, err := http.Get(server.URL + "/v1/reviews")
	if err != nil {
		t.Fatalf("list request: %v", err)
	}
	defer listResponse.Body.Close()
	var entries []pdfremap.ReviewEntry
	if err := json.NewDecoder(listResponse.Body).Decode(&entries); err != nil {
		t.Fatalf("decode reviews: %v", err)
	}
	approved := 0
	for _, entry := range entries {
		if entry.Decision == pdfremap.DecisionApproved {
			approved++
		}
	}
	if approved != 1 {
		t.Fatalf("approved reviews = %d, want 1", approved)
	}

	missing, err := http.Get(server.URL + "/v1/documents/none/versions/missing")
	if err != nil {
		t.Fatalf("missing version request: %v", err)
	}
	defer missing.Body.Close()
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("missing version status = %d, want 404", missing.StatusCode)
	}
}

func TestHTTPPutVersionRoundTrip(t *testing.T) {
	service := pdfremap.NewService(filepath.Join(t.TempDir(), "reviews.json"))
	server := httptest.NewServer(pdfremap.NewHTTPHandler(service))
	defer server.Close()

	version := mock.Base()
	payload, _ := json.Marshal(version)
	request, err := http.NewRequest(http.MethodPut,
		server.URL+"/v1/documents/"+mock.DocID+"/versions/v1-base", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("put version: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("put status = %d", response.StatusCode)
	}

	got, err := service.GetVersion(mock.DocID, "v1-base")
	if err != nil {
		t.Fatalf("GetVersion: %v", err)
	}
	if len(got.Pages) != len(version.Pages) {
		t.Fatalf("stored pages = %d, want %d", len(got.Pages), len(version.Pages))
	}
}
