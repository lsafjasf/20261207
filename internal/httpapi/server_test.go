package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"redaction-gateway/internal/domain"
	"redaction-gateway/internal/imaging"
)

func TestHTTPEndToEndWorkflowAndJSONReceipt(t *testing.T) {
	t.Parallel()

	server, _, directory := newHTTPTestServer(t)
	client := server.Client()
	fixture, err := imaging.NewSensitiveFixturePNG()
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}

	response, data := jsonRequest(t, client, http.MethodGet, server.URL+"/healthz", nil)
	if response.StatusCode != http.StatusOK || !strings.Contains(string(data), `"status":"ok"`) {
		t.Fatalf("health status=%d body=%s", response.StatusCode, data)
	}

	caseID := uploadCase(t, server, fixture, string(domain.PurposeModelTraining), "http-admin", string(domain.RoleAdmin))

	operatorActor := map[string]any{"actor": domain.Actor{ID: "http-operator", Role: domain.RoleOperator}}
	reviewerActor := map[string]any{"actor": domain.Actor{ID: "http-reviewer", Role: domain.RoleReviewer}}

	response, data = jsonRequest(t, client, http.MethodPost, server.URL+"/v1/cases/"+caseID+"/detect", operatorActor)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("detect status=%d body=%s", response.StatusCode, data)
	}
	detected := decodeJSON[caseResponse](t, data)
	if detected.Status != string(domain.StatusDetected) {
		t.Fatalf("detected status = %s", detected.Status)
	}

	response, data = jsonRequest(t, client, http.MethodPost, server.URL+"/v1/cases/"+caseID+"/review/confirm", reviewerActor)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("confirm status=%d body=%s", response.StatusCode, data)
	}

	response, data = jsonRequest(t, client, http.MethodPost, server.URL+"/v1/cases/"+caseID+"/redact", operatorActor)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("redact status=%d body=%s", response.StatusCode, data)
	}

	modelPayload := map[string]any{
		"actor": domain.Actor{ID: "http-operator", Role: domain.RoleOperator},
		"model": "http-mock-model",
	}
	response, data = jsonRequest(t, client, http.MethodPost, server.URL+"/v1/cases/"+caseID+"/model-calls", modelPayload)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("model call status=%d body=%s", response.StatusCode, data)
	}
	modelResult := decodeJSON[struct {
		ModelCall struct {
			Status string `json:"status"`
			Model  string `json:"model"`
		} `json:"model_call"`
	}](t, data)
	if modelResult.ModelCall.Status != "succeeded" || modelResult.ModelCall.Model != "http-mock-model" {
		t.Fatalf("unexpected model response: %+v", modelResult.ModelCall)
	}

	accessPayload := map[string]any{
		"actor":  domain.Actor{ID: "http-security", Role: domain.RoleSecurity},
		"reason": "HTTP endpoint restoration reason for audit",
	}
	response, data = jsonRequest(t, client, http.MethodPost, server.URL+"/v1/cases/"+caseID+"/original-access", accessPayload)
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("original access status=%d body=%s", response.StatusCode, data)
	}
	accessResult := decodeJSON[struct {
		Access struct {
			ID        string `json:"id"`
			ReceiptID string `json:"receipt_id"`
			Decision  string `json:"decision"`
		} `json:"access"`
		Receipt     domain.Receipt `json:"receipt"`
		DownloadURL string         `json:"download_url"`
	}](t, data)
	if accessResult.Access.Decision != "granted" || accessResult.Receipt.RestorationReason == "" {
		t.Fatalf("unexpected access result: %+v", accessResult)
	}

	downloadResponse, err := client.Get(server.URL + accessResult.DownloadURL)
	if err != nil {
		t.Fatalf("download original: %v", err)
	}
	downloaded, _ := io.ReadAll(downloadResponse.Body)
	_ = downloadResponse.Body.Close()
	if downloadResponse.StatusCode != http.StatusOK || !bytes.Equal(downloaded, fixture) {
		t.Fatalf("download status=%d bytes-match=%v", downloadResponse.StatusCode, bytes.Equal(downloaded, fixture))
	}
	if disposition := downloadResponse.Header.Get("Content-Disposition"); !strings.Contains(disposition, "attachment") || !strings.Contains(disposition, ".png") {
		t.Fatalf("unexpected content disposition: %q", disposition)
	}

	response, data = jsonRequest(t, client, http.MethodGet, server.URL+"/v1/receipts", nil)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("list receipts status=%d body=%s", response.StatusCode, data)
	}
	receiptList := decodeJSON[struct {
		Receipts []domain.Receipt `json:"receipts"`
	}](t, data)
	if len(receiptList.Receipts) == 0 {
		t.Fatal("receipt API returned no receipts")
	}

	rollbackPayload := map[string]any{
		"actor":   domain.Actor{ID: "http-security", Role: domain.RoleSecurity},
		"version": "v1",
	}
	response, data = jsonRequest(t, client, http.MethodPost, server.URL+"/v1/policies/rollback", rollbackPayload)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("rollback status=%d body=%s", response.StatusCode, data)
	}

	persistedReceiptsData, err := os.ReadFile(filepath.Join(directory, "receipts.json"))
	if err != nil {
		t.Fatalf("read receipt file: %v", err)
	}
	var persistedReceipts []domain.Receipt
	if err := json.Unmarshal(persistedReceiptsData, &persistedReceipts); err != nil {
		t.Fatalf("parse receipt file: %v", err)
	}
	var foundOriginalReceipt bool
	for _, receipt := range persistedReceipts {
		if receipt.ID == accessResult.Access.ReceiptID &&
			receipt.Type == "original_image_access" &&
			receipt.Operator.ID == "http-security" &&
			receipt.Operator.Role == domain.RoleSecurity &&
			receipt.RestorationReason == "HTTP endpoint restoration reason for audit" &&
			receipt.Decision == "granted" {
			foundOriginalReceipt = true
		}
	}
	if !foundOriginalReceipt {
		t.Fatalf("original access receipt not persisted with operator and reason: %#v", persistedReceipts)
	}
}
