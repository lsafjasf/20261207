package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"multimodal-search/internal/mock"
	"multimodal-search/internal/model"
	"multimodal-search/internal/service"
)

func newHandler(t *testing.T) http.Handler {
	t.Helper()
	corpus, err := mock.Load(filepath.Join("..", "..", "testdata", "mock_samples.json"))
	if err != nil {
		t.Fatalf("load mock: %v", err)
	}
	svc, err := service.New(corpus, t.TempDir())
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	return NewHandler(svc)
}

func TestSearchEndpointGroupsModalities(t *testing.T) {
	handler := newHandler(t)
	body := bytes.NewBufferString(`{"term":"lighthouse"}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/search", body)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
	}

	var payload struct {
		Receipt struct {
			QueryID       string `json:"query_id"`
			ExactHitCount int    `json:"exact_hit_count"`
		} `json:"receipt"`
		Hits map[string][]struct {
			Modality   model.Modality   `json:"modality"`
			Coordinate model.Coordinate `json:"coordinate"`
			MatchKind  model.MatchKind  `json:"match_kind"`
		} `json:"hits_by_modality"`
		Associations []map[string]any `json:"cross_modal_associations"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if payload.Receipt.QueryID == "" || payload.Receipt.ExactHitCount != 3 {
		t.Fatalf("unexpected payload: %+v", payload.Receipt)
	}
	if len(payload.Hits) != 3 {
		t.Fatalf("expected 3 modality groups, got %d", len(payload.Hits))
	}
	if len(payload.Associations) != 1 {
		t.Fatalf("expected one association, got %d", len(payload.Associations))
	}
	for modality, hits := range payload.Hits {
		for _, hit := range hits {
			if string(hit.Modality) != modality {
				t.Fatalf("hit leaked across modality group %s: %+v", modality, hit)
			}
		}
	}
}

func TestSearchEndpointValidation(t *testing.T) {
	handler := newHandler(t)
	req := httptest.NewRequest(http.MethodPost, "/v1/search", bytes.NewBufferString(`{"term":" "}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestDeleteEndpoint(t *testing.T) {
	handler := newHandler(t)

	delReq := httptest.NewRequest(http.MethodDelete, "/v1/assets/img-coast-01", nil)
	delRec := httptest.NewRecorder()
	handler.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete status = %d, body %s", delRec.Code, delRec.Body.String())
	}

	missingReq := httptest.NewRequest(http.MethodDelete, "/v1/assets/gone", nil)
	missingRec := httptest.NewRecorder()
	handler.ServeHTTP(missingRec, missingReq)
	if missingRec.Code != http.StatusNotFound {
		t.Fatalf("missing delete status = %d, want 404", missingRec.Code)
	}
}
