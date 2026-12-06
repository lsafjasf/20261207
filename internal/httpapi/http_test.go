package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"feedback/deckpatch/internal/domain"
	"feedback/deckpatch/internal/service"
	"feedback/deckpatch/internal/store"
)

func newTestServer(t *testing.T) (http.Handler, *service.Service) {
	t.Helper()
	root := filepath.Join("..", "..")
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(st, time.Minute)
	if err := svc.Seed(filepath.Join(root, "testdata", "seed", "deck.json"),
		filepath.Join(root, "testdata", "seed", "evidence.json")); err != nil {
		t.Fatal(err)
	}
	return New(svc).Routes(), svc
}

func do(t *testing.T, h http.Handler, method, path, body string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode response: %v body=%s", err, rec.Body.String())
		}
	}
	return rec, out
}

func TestIngestAcceptHTTP(t *testing.T) {
	h, _ := newTestServer(t)
	mockAbs, _ := filepath.Abs(filepath.Join("..", "..", "testdata", "mock", "annotations.json"))

	rec, body := do(t, h, http.MethodPost, "/v1/annotations/ingest",
		`{"mockFile":"`+mockAbs+`","index":0,"lang":"zh"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("ingest status = %d body=%v", rec.Code, body)
	}
	annID, _ := body["id"].(string)

	rec, body = do(t, h, http.MethodPost, "/v1/annotations/"+annID+"/accept", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("accept status = %d body=%v", rec.Code, body)
	}
	if body["phase"] != string(domain.PhaseAccepted) {
		t.Fatalf("phase = %v", body["phase"])
	}

	rec, _ = do(t, h, http.MethodGet, "/v1/decks/deck-1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get deck status = %d", rec.Code)
	}

	rec, body = do(t, h, http.MethodPost, "/v1/annotations/"+annID+"/accept", "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("repeat accept status = %d body=%v", rec.Code, body)
	}
}

func TestRejectRestoresHTTP(t *testing.T) {
	h, _ := newTestServer(t)
	mockAbs, _ := filepath.Abs(filepath.Join("..", "..", "testdata", "mock", "annotations.json"))
	_, body := do(t, h, http.MethodPost, "/v1/annotations/ingest",
		`{"mockFile":"`+mockAbs+`","index":2,"lang":"en"}`)
	annID, _ := body["id"].(string)

	rec, body := do(t, h, http.MethodPost, "/v1/annotations/"+annID+"/reject",
		`{"reason":"review declined"}`)
	if rec.Code != http.StatusOK || body["phase"] != string(domain.PhaseRejected) {
		t.Fatalf("reject failed: code=%d body=%v", rec.Code, body)
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/leases", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("leases status = %d", rec.Code)
	}
	var leases []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &leases); err != nil {
		t.Fatalf("decode leases: %v", err)
	}
	if len(leases) == 0 || leases[0]["released"] != true {
		t.Fatalf("lease not released: %v", leases)
	}
}

func TestEvidenceWithdrawHTTP(t *testing.T) {
	h, _ := newTestServer(t)
	mockAbs, _ := filepath.Abs(filepath.Join("..", "..", "testdata", "mock", "annotations.json"))
	_, body := do(t, h, http.MethodPost, "/v1/annotations/ingest",
		`{"mockFile":"`+mockAbs+`","index":1}`)
	annID, _ := body["id"].(string)

	rec, body := do(t, h, http.MethodPost, "/v1/evidence/ev-market-share/withdraw", "")
	if rec.Code != http.StatusOK || body["status"] != string(domain.EvidenceWithdrawn) {
		t.Fatalf("withdraw failed: code=%d body=%v", rec.Code, body)
	}

	_, body = do(t, h, http.MethodGet, "/v1/annotations/"+annID, "")
	if body["phase"] != string(domain.PhaseInvalid) {
		t.Fatalf("phase = %v", body["phase"])
	}
}
