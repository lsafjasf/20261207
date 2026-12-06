package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"commitd/internal/commit"
	"commitd/internal/mocksummary"
	"commitd/internal/store"
)

func newTestServer(t *testing.T) (http.Handler, *commit.Service) {
	t.Helper()
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, err := commit.NewService(st, mocksummary.New())
	if err != nil {
		t.Fatal(err)
	}
	return New(svc).Handler(), svc
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	var out map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode response %q: %v", rec.Body.String(), err)
		}
	}
	return rec.Code, out
}

func asSlice(t *testing.T, v any) []any {
	t.Helper()
	s, ok := v.([]any)
	if !ok {
		t.Fatalf("expected array, got %T", v)
	}
	return s
}

func TestEndToEndFlow(t *testing.T) {
	h, _ := newTestServer(t)

	status, body := doJSON(t, h, "POST", "/changes/refresh", map[string]string{"repo": "app"})
	if status != http.StatusOK {
		t.Fatalf("refresh status %d: %v", status, body)
	}
	units := asSlice(t, body["changeUnits"])
	ids := make([][]string, 0, 2)
	half := len(units) / 2
	firstSet, secondSet := []string{}, []string{}
	for i, u := range units {
		m := u.(map[string]any)
		id := m["id"].(string)
		if i < half {
			firstSet = append(firstSet, id)
		} else {
			secondSet = append(secondSet, id)
		}
	}
	ids = append(ids, firstSet, secondSet)

	status, body = doJSON(t, h, "POST", "/candidates", map[string]any{"changeUnitIds": ids})
	if status != http.StatusCreated {
		t.Fatalf("candidates status %d: %v", status, body)
	}
	cands := asSlice(t, body["candidates"])
	candIDs := []string{
		cands[0].(map[string]any)["id"].(string),
		cands[1].(map[string]any)["id"].(string),
	}

	// First proposal, then edit one segment piecewise.
	status, body = doJSON(t, h, "POST", "/proposals", map[string]any{
		"candidateIds": []string{candIDs[0]}, "author": "ada",
	})
	if status != http.StatusCreated {
		t.Fatalf("create proposal %d: %v", status, body)
	}
	proposal := body
	pid := proposal["id"].(string)
	order := asSlice(t, proposal["segmentOrder"])
	segKey := order[0].(string)

	status, body = doJSON(t, h, "PUT", "/proposals/"+pid+"/segments/"+segKey, map[string]string{
		"body": "human edited body", "editor": "grace",
	})
	if status != http.StatusOK {
		t.Fatalf("edit segment %d: %v", status, body)
	}
	status, body = doJSON(t, h, "GET", "/proposals/"+pid+"/segments/"+segKey+"/history", nil)
	if status != http.StatusOK || len(asSlice(t, body["versions"])) != 2 {
		t.Fatalf("segment history must retain both versions, status=%d body=%v", status, body)
	}

	status, body = doJSON(t, h, "POST", "/proposals/"+pid+"/reviews", map[string]string{
		"reviewer": "r1", "status": "approved",
	})
	if status != http.StatusOK || body["status"] != "submitted" {
		t.Fatalf("approval should submit proposal, status=%d body=%v", status, body)
	}

	// Second approved proposal.
	_, body2 := doJSON(t, h, "POST", "/proposals", map[string]any{
		"candidateIds": []string{candIDs[1]}, "author": "ada",
	})
	pid2 := body2["id"].(string)
	doJSON(t, h, "POST", "/proposals/"+pid2+"/reviews", map[string]string{
		"reviewer": "r1", "status": "approved",
	})

	status, body = doJSON(t, h, "POST", "/merges", map[string]any{
		"proposalIds": []string{pid, pid2},
	})
	if status != http.StatusCreated {
		t.Fatalf("merge %d: %v", status, body)
	}
	mergeID := body["id"].(string)
	if len(asSlice(t, body["sources"])) != 2 {
		t.Fatal("merged commit must retain both sources")
	}

	status, body = doJSON(t, h, "GET", "/merges/"+mergeID+"/verify", nil)
	if status != http.StatusOK || body["inSync"] != true {
		t.Fatalf("fresh merge should verify in sync, status=%d body=%v", status, body)
	}
}

func TestUnknownTestNeverReportedAsPassedOverHTTP(t *testing.T) {
	h, _ := newTestServer(t)
	doJSON(t, h, "POST", "/changes/refresh", map[string]string{"repo": "app"})
	_, changes := doJSON(t, h, "GET", "/changes", nil)

	var unknownID string
	for _, u := range asSlice(t, changes["changeUnits"]) {
		m := u.(map[string]any)
		if m["testStatus"] == "unknown" {
			unknownID = m["id"].(string)
		}
	}
	if unknownID == "" {
		t.Fatal("fixture must include an unknown-status change unit")
	}
	status, body := doJSON(t, h, "POST", "/candidates", map[string]any{
		"changeUnitIds": [][]string{{unknownID}},
	})
	if status != http.StatusCreated {
		t.Fatalf("candidate creation failed: %d %v", status, body)
	}
	cand := asSlice(t, body["candidates"])[0].(map[string]any)
	for _, c := range asSlice(t, cand["testClaims"]) {
		claim := c.(map[string]any)
		if claim["status"] == "passed" {
			t.Fatal("unknown test must never be reported as passed")
		}
	}
}

func TestMergeRejectsDraftProposal(t *testing.T) {
	h, _ := newTestServer(t)
	doJSON(t, h, "POST", "/changes/refresh", map[string]string{"repo": "app"})
	_, changes := doJSON(t, h, "GET", "/changes", nil)
	unitID := changes["changeUnits"].([]any)[0].(map[string]any)["id"].(string)
	_, cbody := doJSON(t, h, "POST", "/candidates", map[string]any{
		"changeUnitIds": [][]string{{unitID}},
	})
	candID := cbody["candidates"].([]any)[0].(map[string]any)["id"].(string)
	_, pbody := doJSON(t, h, "POST", "/proposals", map[string]any{
		"candidateIds": []string{candID},
	})
	pid := pbody["id"].(string)

	status, body := doJSON(t, h, "POST", "/merges", map[string]any{
		"proposalIds": []string{pid},
	})
	if status != http.StatusConflict {
		t.Fatalf("draft merge must be 409 conflict, got %d %v", status, body)
	}
}
