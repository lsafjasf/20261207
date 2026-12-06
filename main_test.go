package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestServer(t *testing.T) *server {
	t.Helper()
	repo, err := openRepository(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatalf("openRepository: %v", err)
	}
	return &server{repo: repo, adminToken: "test-token"}
}

func do(t *testing.T, srv *server, method, path, body, token string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, reader)
	if token != "" {
		req.Header.Set("X-Admin-Token", token)
	}
	rec := httptest.NewRecorder()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux := http.NewServeMux()
		mux.HandleFunc("POST /memories", srv.handleCreateMemory)
		mux.HandleFunc("POST /candidates/{id}/confirm", srv.handleConfirmCandidate)
		mux.HandleFunc("PUT /translations/{id}", srv.handleUpdateTranslation)
		mux.HandleFunc("GET /compare", srv.requirePermission(srv.handleCompare))
		mux.ServeHTTP(w, r)
	})
	handler.ServeHTTP(rec, req)
	var parsed map[string]any
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &parsed)
	}
	return rec, parsed
}

func TestKnownPhraseMergesHighConfidence(t *testing.T) {
	srv := newTestServer(t)
	rec, body := do(t, srv, "POST", "/memories", `{"text":"我喜欢咖啡","lang":"zh"}`, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("状态码 = %d", rec.Code)
	}
	translations := body["translations"].(map[string]any)
	if len(translations) != 3 {
		t.Fatalf("高置信译法应直接合并 3 种语言, 实际 %d", len(translations))
	}
	if body["sourceLang"] != "zh" || body["originalText"] != "我喜欢咖啡" {
		t.Fatal("应保留原句与来源语言")
	}
	if body["confirmedAt"] == "" {
		t.Fatal("应保留确认时间")
	}
	if len(srv.repo.data.Candidates) != 0 {
		t.Fatal("高置信翻译不应生成候选")
	}
}

func TestLowConfidenceNeedsConfirmation(t *testing.T) {
	srv := newTestServer(t)
	rec, body := do(t, srv, "POST", "/memories", `{"text":"我偏爱手冲单品","lang":"zh"}`, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("状态码 = %d", rec.Code)
	}
	if len(body["translations"].(map[string]any)) != 0 {
		t.Fatal("低置信翻译不应直接合并")
	}
	if len(srv.repo.data.Candidates) != 3 {
		t.Fatalf("低置信应生成 3 个候选, 实际 %d", len(srv.repo.data.Candidates))
	}
	// 确认后合并
	var candID string
	for id := range srv.repo.data.Candidates {
		candID = id
	}
	rec, body = do(t, srv, "POST", "/candidates/"+candID+"/confirm", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("确认状态码 = %d", rec.Code)
	}
	if body["source"] != "human" {
		t.Fatal("人工确认的译法来源应为 human")
	}
	// 重复确认应冲突
	rec, _ = do(t, srv, "POST", "/candidates/"+candID+"/confirm", "", "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("重复确认状态码 = %d", rec.Code)
	}
}

func TestTranslationChangeRecomputesReferences(t *testing.T) {
	srv := newTestServer(t)
	_, bodyA := do(t, srv, "POST", "/memories", `{"text":"我喜欢咖啡","lang":"zh"}`, "")
	_, bodyB := do(t, srv, "POST", "/memories", `{"text":"I like coffee","lang":"en"}`, "")
	memAID := bodyA["id"].(string)
	memBID := bodyB["id"].(string)

	var trID string
	for lang, raw := range bodyA["translations"].(map[string]any) {
		if lang == "en" {
			trID = raw.(map[string]any)["id"].(string)
		}
	}
	tr := srv.repo.data.Memories[memAID].Translations["en"]
	if len(tr.References) != 1 || tr.References[0] != memBID {
		t.Fatalf("同义记忆应被引用, 实际 %v", tr.References)
	}

	// 旧译法变化为不同语义 → 引用重算 + 冲突记录
	rec, body := do(t, srv, "PUT", "/translations/"+trID, `{"text":"I like tea"}`, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 = %d", rec.Code)
	}
	if body["version"].(float64) != 2 {
		t.Fatal("译法变化应递增版本号")
	}
	if len(body["references"].([]any)) != 0 {
		t.Fatal("语义变化后引用应被重新计算清空")
	}
	if len(srv.repo.data.Conflicts) != 1 {
		t.Fatalf("应记录 1 条冲突, 实际 %d", len(srv.repo.data.Conflicts))
	}
}

func TestCompareRequiresPermission(t *testing.T) {
	srv := newTestServer(t)
	_, bodyA := do(t, srv, "POST", "/memories", `{"text":"我喜欢咖啡","lang":"zh"}`, "")
	_, bodyB := do(t, srv, "POST", "/memories", `{"text":"I like coffee","lang":"en"}`, "")
	_, bodyC := do(t, srv, "POST", "/memories", `{"text":"我喜欢茶","lang":"zh"}`, "")

	path := "/compare?a=" + bodyA["id"].(string) + "&b=" + bodyB["id"].(string)
	rec, _ := do(t, srv, "GET", path, "", "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("无权限应 403, 实际 %d", rec.Code)
	}
	rec, body := do(t, srv, "GET", path, "", "test-token")
	if rec.Code != http.StatusOK || body["sameFact"] != true {
		t.Fatalf("同义表达应对照为同一事实: %v", body)
	}
	path = "/compare?a=" + bodyA["id"].(string) + "&b=" + bodyC["id"].(string)
	_, body = do(t, srv, "GET", path, "", "test-token")
	if body["sameFact"] != false {
		t.Fatal("咖啡与茶是相似偏好但并非同一事实")
	}
}

func TestReceiptsPersistedToJSON(t *testing.T) {
	srv := newTestServer(t)
	do(t, srv, "POST", "/memories", `{"text":"我喜欢咖啡","lang":"zh"}`, "")
	raw, err := os.ReadFile(srv.repo.path)
	if err != nil {
		t.Fatalf("读取存储文件: %v", err)
	}
	var persisted Store
	if err := json.Unmarshal(raw, &persisted); err != nil {
		t.Fatalf("存储文件应为合法 JSON: %v", err)
	}
	if len(persisted.Receipts) == 0 || len(persisted.Memories) != 1 {
		t.Fatal("回执与记忆应保存到 JSON 文件")
	}
}
