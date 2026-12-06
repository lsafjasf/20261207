package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"deckflow/internal/service"
)

func newTestServer(t *testing.T) (http.Handler, *service.Service) {
	t.Helper()
	store, err := service.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	svc := service.New(store)
	return New(svc).Routes(), svc
}

func do(t *testing.T, h http.Handler, method, path, caller, role string, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	if caller != "" {
		req.Header.Set("X-Caller", caller)
		req.Header.Set("X-Role", role)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	out := map[string]any{}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode object response %q: %v", rec.Body.String(), err)
		}
	}
	return rec.Code, out
}

// doArray 用于解析返回 JSON 数组的接口。
func doArray(t *testing.T, h http.Handler, method, path, caller, role string, body any) (int, []any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("X-Caller", caller)
	req.Header.Set("X-Role", role)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	out := []any{}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode array response %q: %v", rec.Body.String(), err)
		}
	}
	return rec.Code, out
}

func id(m map[string]any) string { return m["id"].(string) }

// TestEndToEndFlow 跑通从材料接入到发布快照的完整 HTTP 链路。
func TestEndToEndFlow(t *testing.T) {
	h, _ := newTestServer(t)

	// 无身份头被拒。
	if code, _ := do(t, h, "GET", "/api/workflow", "", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", code)
	}

	// ingest：接入材料。
	code, doc := do(t, h, "POST", "/api/documents", "ed1", "editor", map[string]any{
		"title": "研究材料",
		"paragraphs": []map[string]any{
			{"stable_key": "p1", "text": "版本绑定与可追溯是核心要求。"},
		},
	})
	if code != http.StatusCreated {
		t.Fatalf("ingest status = %d body=%v", code, doc)
	}
	docID := id(doc)

	// 推进到 evidence 并创建证据。
	if code, _ := do(t, h, "POST", "/api/workflow/advance", "admin1", "admin", nil); code != http.StatusOK {
		t.Fatalf("advance 1 failed: %d", code)
	}
	code, _ = doArray(t, h, "GET", "/api/documents", "ed1", "editor", nil)
	if code != http.StatusOK {
		t.Fatalf("list docs: %d", code)
	}
	versionID := doc["version_ids"].([]any)[0].(string)

	code, versionBody := do(t, h, "GET", "/api/versions/"+versionID, "ed1", "editor", nil)
	if code != http.StatusOK {
		t.Fatalf("get version: %d", code)
	}
	paragraphID := versionBody["paragraphs"].([]any)[0].(map[string]any)["id"].(string)

	code, ev := do(t, h, "POST", "/api/evidence", "ed1", "editor", map[string]any{
		"version_id": versionID, "paragraph_id": paragraphID, "quote": "版本绑定与可追溯",
	})
	if code != http.StatusCreated {
		t.Fatalf("create evidence: %d %v", code, ev)
	}
	evidenceID := id(ev)

	// 推进到 draft，建页面与主张。
	if code, _ := do(t, h, "POST", "/api/workflow/advance", "admin1", "admin", nil); code != http.StatusOK {
		t.Fatalf("advance 2 failed: %d", code)
	}
	code, slide := do(t, h, "POST", "/api/slides", "ed1", "editor", map[string]any{"title": "首页"})
	if code != http.StatusCreated {
		t.Fatalf("create slide: %d", code)
	}
	slideID := id(slide)
	code, claim := do(t, h, "POST", "/api/claims", "ed1", "editor", map[string]any{
		"slide_id": slideID, "text": "主张可回到原文", "evidence_id": evidenceID,
	})
	if code != http.StatusCreated {
		t.Fatalf("create claim: %d %v", code, claim)
	}

	// mock 候选并采纳。
	code, cands := doArray(t, h, "POST", "/api/slides/"+slideID+"/candidates", "ed1", "editor",
		map[string]any{"kind": "title"})
	if code != http.StatusCreated {
		t.Fatalf("candidates: %d", code)
	}
	candID := cands[0].(map[string]any)["id"].(string)
	if code, body := do(t, h, "POST", "/api/candidates/"+candID+"/handle", "ed1", "editor",
		map[string]any{"accept": true}); code != http.StatusOK {
		t.Fatalf("accept candidate: %d %v", code, body)
	}

	// 进入 review，确认页面。
	if code, _ := do(t, h, "POST", "/api/workflow/advance", "admin1", "admin", nil); code != http.StatusOK {
		t.Fatalf("advance 3 failed: %d", code)
	}
	if code, body := do(t, h, "POST", "/api/slides/"+slideID+"/confirm", "rv1", "reviewer", nil); code != http.StatusOK {
		t.Fatalf("confirm slide: %d %v", code, body)
	}

	// 投递引用关系（reviewer）。
	code, citation := do(t, h, "POST", "/api/deliveries/citations", "rv1", "reviewer", nil)
	if code != http.StatusCreated {
		t.Fatalf("citations delivery: %d %v", code, citation)
	}

	// 溯源能回到段落原文。
	code, trace := do(t, h, "GET", "/api/slides/"+slideID+"/trace", "rv1", "reviewer", nil)
	if code != http.StatusOK {
		t.Fatalf("trace: %d", code)
	}
	claims := trace["claims"].([]any)
	evidenceNode := claims[0].(map[string]any)["evidence"].(map[string]any)
	if evidenceNode["paragraph_text"] != "版本绑定与可追溯是核心要求。" {
		t.Fatalf("trace did not return source paragraph: %v", evidenceNode)
	}

	// 发布快照（admin）。
	if code, _ := do(t, h, "POST", "/api/workflow/advance", "admin1", "admin", nil); code != http.StatusOK {
		t.Fatalf("advance 4 failed: %d", code)
	}
	code, snapshot := do(t, h, "POST", "/api/deliveries/snapshot", "admin1", "admin", nil)
	if code != http.StatusCreated {
		t.Fatalf("snapshot: %d %v", code, snapshot)
	}
	_ = docID
}
