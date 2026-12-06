package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"speakerdesk/internal/seed"
	"speakerdesk/internal/service"
)

func newTestServer(t *testing.T) (*Server, *service.Service) {
	t.Helper()
	dir := t.TempDir()
	svc, err := service.New(service.Config{
		StatePath:     filepath.Join(dir, "state.json"),
		RevisionsPath: filepath.Join(dir, "revisions.json"),
		DefaultTTL:    time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := seed.Load(svc); err != nil {
		t.Fatal(err)
	}
	return New(svc), svc
}

func do(t *testing.T, h http.Handler, method, path string, body any) httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return *rec
}

func decodeBody[T any](t *testing.T, rec httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("解码响应失败: %v body=%s", err, rec.Body.String())
	}
	return v
}

func TestHTTPEndToEndReassignFlow(t *testing.T) {
	h, _ := newTestServer(t)

	if rec := do(t, h, http.MethodGet, "/health", nil); rec.Code != http.StatusOK {
		t.Fatalf("health 状态码异常: %d", rec.Code)
	}

	cpRec := do(t, h, http.MethodPost, "/api/checkpoints", map[string]string{"reason": "http 流程"})
	if cpRec.Code != http.StatusCreated {
		t.Fatalf("创建检查点失败: %d %s", cpRec.Code, cpRec.Body.String())
	}
	cp := decodeBody[map[string]any](t, cpRec)
	cpID := cp["id"].(string)

	leaseRec := do(t, h, http.MethodPost, "/api/leases", map[string]any{
		"resourceId": "utterance:u1",
		"holder":     "operator",
		"ttlSeconds": 60,
	})
	if leaseRec.Code != http.StatusCreated {
		t.Fatalf("获取租约失败: %d %s", leaseRec.Code, leaseRec.Body.String())
	}
	lease := decodeBody[map[string]any](t, leaseRec)
	leaseID := lease["id"].(string)

	// 无租约改派应冲突。
	bad := do(t, h, http.MethodPost, "/api/utterances/u1/reassign", map[string]any{
		"speakerId": "sp-alice", "holder": "x", "checkpointId": cpID,
	})
	if bad.Code != http.StatusConflict {
		t.Fatalf("无租约应 409，实际 %d", bad.Code)
	}

	ok := do(t, h, http.MethodPost, "/api/utterances/u1/reassign", map[string]any{
		"speakerId":    "sp-alice",
		"leaseId":      leaseID,
		"holder":       "operator",
		"checkpointId": cpID,
		"reason":       "人工确认",
		"source":       "manual",
	})
	if ok.Code != http.StatusOK {
		t.Fatalf("改派失败: %d %s", ok.Code, ok.Body.String())
	}
	rev := decodeBody[map[string]any](t, ok)
	if rev["fromStatus"] != "unassigned" || rev["toSpeakerId"] != "sp-alice" {
		t.Fatalf("修订应保留旧值: %v", rev)
	}

	revs := do(t, h, http.MethodGet, "/api/revisions", nil)
	if revs.Code != http.StatusOK {
		t.Fatalf("查询修订失败: %d", revs.Code)
	}
	list := decodeBody[[]map[string]any](t, revs)
	if len(list) != 1 {
		t.Fatalf("应有 1 条修订，实际 %d", len(list))
	}

	sums := do(t, h, http.MethodGet, "/api/summaries", nil)
	sumList := decodeBody[[]map[string]any](t, sums)
	found := false
	for _, m := range sumList {
		if m["speakerId"] == "sp-alice" {
			found = true
		}
	}
	if !found {
		t.Fatal("摘要应包含 alice")
	}

	// 回滚检查点。
	restore := do(t, h, http.MethodPost, "/api/checkpoints/"+cpID+"/restore", map[string]any{
		"actor": "operator", "reason": "回滚",
	})
	if restore.Code != http.StatusOK {
		t.Fatalf("回滚失败: %d %s", restore.Code, restore.Body.String())
	}
	u := do(t, h, http.MethodGet, "/api/utterances/u1", nil)
	got := decodeBody[map[string]any](t, u)
	anchor := got["anchor"].(map[string]any)
	if anchor["status"] != "unassigned" {
		t.Fatalf("回滚后应未归属: %v", anchor)
	}
}

func TestHTTPReconnectKeepsAnchor(t *testing.T) {
	h, _ := newTestServer(t)
	cp := decodeBody[map[string]any](t, do(t, h, http.MethodPost, "/api/checkpoints", map[string]string{}))
	lease := decodeBody[map[string]any](t, do(t, h, http.MethodPost, "/api/leases", map[string]any{
		"resourceId": "utterance:u2", "holder": "op", "ttlSeconds": 60,
	}))
	do(t, h, http.MethodPost, "/api/utterances/u2/reassign", map[string]any{
		"speakerId": "sp-bob", "leaseId": lease["id"], "holder": "op",
		"checkpointId": cp["id"], "source": "manual",
	})

	do(t, h, http.MethodPost, "/api/ingest", map[string]any{
		"segments": []map[string]any{
			{"id": "u2", "text": "重连覆盖文本", "startMs": 1, "endMs": 99},
		},
	})
	got := decodeBody[map[string]any](t, do(t, h, http.MethodGet, "/api/utterances/u2", nil))
	if got["text"] != "重连覆盖文本" {
		t.Fatal("文本应被覆盖")
	}
	anchor := got["anchor"].(map[string]any)
	if anchor["speakerId"] != "sp-bob" {
		t.Fatalf("锚点必须保留: %v", anchor)
	}
}
