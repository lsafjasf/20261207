package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"redaction-gateway/internal/httpapi"
	"redaction-gateway/internal/service"
)

func newHTTPTestServer(t *testing.T) (*httptest.Server, *service.Service, string) {
	t.Helper()
	directory := t.TempDir()
	application, err := service.New(directory)
	if err != nil {
		t.Fatalf("create service: %v", err)
	}
	server := httptest.NewServer(httpapi.New(application).Handler())
	t.Cleanup(server.Close)
	return server, application, directory
}

func jsonRequest(t *testing.T, client *http.Client, method, url string, payload any) (*http.Response, []byte) {
	t.Helper()
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		body = bytes.NewReader(data)
	}
	request, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	data, err := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return response, data
}

func decodeJSON[T any](t *testing.T, data []byte) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatalf("decode JSON %s: %v", string(data), err)
	}
	return value
}

func uploadCase(t *testing.T, server *httptest.Server, fixture []byte, purpose, actorID, role string) string {
	t.Helper()
	var requestBody bytes.Buffer
	writer := multipart.NewWriter(&requestBody)
	fileWriter, err := writer.CreateFormFile("image", "sensitive.png")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := fileWriter.Write(fixture); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	if err := writer.WriteField("purpose", purpose); err != nil {
		t.Fatalf("write purpose: %v", err)
	}
	if err := writer.WriteField("actor_id", actorID); err != nil {
		t.Fatalf("write actor id: %v", err)
	}
	if err := writer.WriteField("actor_role", role); err != nil {
		t.Fatalf("write actor role: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	request, err := http.NewRequest(http.MethodPost, server.URL+"/v1/cases", &requestBody)
	if err != nil {
		t.Fatalf("create upload request: %v", err)
	}
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatalf("upload case: %v", err)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("upload status = %d body=%s", response.StatusCode, data)
	}
	caseRecord := decodeJSON[caseResponse](t, data)
	return caseRecord.ID
}

type caseResponse struct {
	ID              string `json:"id"`
	Status          string `json:"status"`
	PolicyVersion   string `json:"policy_version"`
	ReviewConfirmed bool   `json:"review_confirmed"`
}
