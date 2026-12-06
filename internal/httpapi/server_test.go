package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"uid4-0060/internal/release"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	service, err := release.NewService(
		release.MockCatalog(time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)),
		release.EmptyState(),
		&release.MemoryStore{},
	)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return httptest.NewServer(New(service))
}

func requestJSON(t *testing.T, client *http.Client, method, url string, body any, wantStatus int) []byte {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		reader = bytes.NewReader(data)
	}
	request, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	if response.StatusCode != wantStatus {
		t.Fatalf("%s %s status=%d want=%d body=%s", method, url, response.StatusCode, wantStatus, payload)
	}
	return payload
}

func decodeResponse(t *testing.T, data []byte, target any) {
	t.Helper()
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatalf("decode response %s: %v", data, err)
	}
}

func TestReviewSendRetractAndImmutableHTTPFlow(t *testing.T) {
	server := newTestServer(t)
	defer server.Close()
	client := server.Client()

	payload := requestJSON(t, client, http.MethodPost, server.URL+"/api/reviews",
		map[string]any{"tenant_id": "acme"}, http.StatusCreated)
	var review release.Review
	decodeResponse(t, payload, &review)
	if len(review.Items) != 7 {
		t.Fatalf("review items=%d want=7", len(review.Items))
	}

	readBack := requestJSON(t, client, http.MethodGet, server.URL+"/api/reviews/"+review.ID, nil, http.StatusOK)
	var sameReview release.Review
	decodeResponse(t, readBack, &sameReview)
	if len(sameReview.Items) != len(review.Items) {
		t.Fatalf("readback items=%d want=%d", len(sameReview.Items), len(review.Items))
	}

	itemPayload := requestJSON(t, client, http.MethodGet,
		server.URL+"/api/reviews/"+review.ID+"/items/diff-0004", nil, http.StatusOK)
	var item release.ReviewItem
	decodeResponse(t, itemPayload, &item)
	if item.Entry.ID != "diff-0004" || item.Preview.Body == "" {
		t.Fatalf("unexpected preview: %#v", item)
	}

	sendPayload := requestJSON(t, client, http.MethodPost,
		server.URL+"/api/reviews/"+review.ID+"/send", nil, http.StatusCreated)
	var snapshot release.Snapshot
	decodeResponse(t, sendPayload, &snapshot)
	if !snapshot.Immutable || snapshot.Digest == "" {
		t.Fatalf("unexpected snapshot: %#v", snapshot)
	}

	deletePayload := requestJSON(t, client, http.MethodDelete,
		server.URL+"/api/snapshots/"+snapshot.ID, nil, http.StatusConflict)
	var conflict struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	decodeResponse(t, deletePayload, &conflict)
	if conflict.Error.Code != "immutable_sent_note" {
		t.Fatalf("immutable error code = %q", conflict.Error.Code)
	}

	requestJSON(t, client, http.MethodPost,
		server.URL+"/api/reviews/"+review.ID+"/send", nil, http.StatusConflict)

	retractPayload := requestJSON(t, client, http.MethodPost,
		server.URL+"/api/tenants/acme/retractions",
		map[string]any{
			"snapshot_id": snapshot.ID,
			"entry_ids":   []string{"diff-0006"},
			"reason":      "compliance export is delayed",
		}, http.StatusCreated)
	var retraction release.Retraction
	decodeResponse(t, retractPayload, &retraction)
	if len(retraction.Diff.Removed) != 1 || len(retraction.Diff.Retained) != len(snapshot.Items)-1 {
		t.Fatalf("retraction diff removed=%d retained=%d", len(retraction.Diff.Removed), len(retraction.Diff.Retained))
	}

	acmeNext := requestJSON(t, client, http.MethodPost, server.URL+"/api/reviews",
		map[string]any{"tenant_id": "acme"}, http.StatusCreated)
	var acmeReview release.Review
	decodeResponse(t, acmeNext, &acmeReview)
	for _, nextItem := range acmeReview.Items {
		if nextItem.Entry.ID == "diff-0006" {
			t.Fatalf("retracted item remained visible to acme")
		}
	}

	globexNext := requestJSON(t, client, http.MethodPost, server.URL+"/api/reviews",
		map[string]any{"tenant_id": "globex"}, http.StatusCreated)
	var globexReview release.Review
	decodeResponse(t, globexNext, &globexReview)
	if len(globexReview.Items) != 2 {
		t.Fatalf("globex items=%d want=2", len(globexReview.Items))
	}

	requestJSON(t, client, http.MethodPost,
		server.URL+"/api/tenants/globex/retractions",
		map[string]any{"snapshot_id": snapshot.ID, "entry_ids": []string{"diff-0001"}},
		http.StatusForbidden)
}

func TestHTTPValidationAndReadbackErrors(t *testing.T) {
	server := newTestServer(t)
	defer server.Close()
	client := server.Client()

	requestJSON(t, client, http.MethodPost, server.URL+"/api/reviews",
		map[string]any{"tenant_id": "globex", "version": "9.0.0"}, http.StatusForbidden)
	requestJSON(t, client, http.MethodGet, server.URL+"/api/reviews/missing", nil, http.StatusNotFound)
	requestJSON(t, client, http.MethodPost, server.URL+"/api/reviews",
		map[string]any{"version": "1.0.0"}, http.StatusBadRequest)

	tenants := requestJSON(t, client, http.MethodGet, server.URL+"/api/tenants", nil, http.StatusOK)
	var listing struct {
		Tenants []release.Tenant `json:"tenants"`
	}
	decodeResponse(t, tenants, &listing)
	if len(listing.Tenants) != 3 {
		t.Fatalf("tenant count=%d want=3", len(listing.Tenants))
	}
}
