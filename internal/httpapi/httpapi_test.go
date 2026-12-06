package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"notescribe/internal/auth"
	"notescribe/internal/httpapi"
	"notescribe/internal/recognize"
	"notescribe/internal/service"
	"notescribe/internal/store"
)

func newServer(t *testing.T) http.Handler {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "data")
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(st, recognize.NewEngine())
	return httpapi.New(svc).Handler()
}

func do(t *testing.T, h http.Handler, method, path, user string, body interface{}) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if user != "" {
		req.Header.Set("X-User-Id", user)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return out
}

func TestRequiresUser(t *testing.T) {
	h := newServer(t)
	rec := do(t, h, http.MethodGet, "/api/v1/pages", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestSeedAndPermissionRedaction(t *testing.T) {
	h := newServer(t)
	rec := do(t, h, http.MethodPost, "/api/v1/mock/seed", "u-annotator", nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("seed: %d %s", rec.Code, rec.Body.String())
	}

	// viewer 看不到原始图像与笔迹区域路径。
	pages := decode[[]map[string]interface{}](t, do(t, h, http.MethodGet, "/api/v1/pages", "u-viewer", nil))
	if len(pages) != 2 {
		t.Fatalf("expected 2 pages, got %d", len(pages))
	}
	if pages[0]["imagePath"] != "" {
		t.Fatalf("viewer must not see imagePath: %v", pages[0])
	}

	// annotator 可以看到图像；页面详情含失败记录。
	view := decode[map[string]interface{}](t, do(t, h, http.MethodGet, "/api/v1/pages/page-scribble", "u-annotator", nil))
	if view["page"] == nil {
		t.Fatal("missing page")
	}
	words := view["words"].([]interface{})
	failures := view["failures"].([]interface{})
	if len(words) == 0 || len(failures) == 0 {
		t.Fatalf("expected words and failures, got %+v", view)
	}
	first := words[0].(map[string]interface{})
	if first["inkRegionPath"] == "" {
		t.Fatal("annotator must see inkRegionPath")
	}
}

func TestConfirmAndAnnotationProtection(t *testing.T) {
	h := newServer(t)
	do(t, h, http.MethodPost, "/api/v1/mock/seed", "u-admin", nil)

	pending := decode[[]map[string]interface{}](t,
		do(t, h, http.MethodGet, "/api/v1/pages/page-scribble/pending", "u-approver", nil))
	var wordID, candidate string
	for _, w := range pending {
		if w["status"] == "pending" {
			wordID = w["id"].(string)
			candidate = w["selected"].(string)
			break
		}
	}
	if wordID == "" {
		t.Fatal("no pending word")
	}

	// annotator 无权确认。
	if rec := do(t, h, http.MethodPost, "/api/v1/words/"+wordID+"/confirm", "u-annotator",
		map[string]string{"candidate": candidate}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}

	rec := do(t, h, http.MethodPost, "/api/v1/words/"+wordID+"/confirm", "u-approver",
		map[string]string{"candidate": candidate})
	if rec.Code != http.StatusOK {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body.String())
	}
	confirmed := decode[map[string]interface{}](t, rec)
	if confirmed["inkRegionPath"] == "" {
		t.Fatal("confirmed word must retain ink region")
	}
	if confirmed["confirmedBy"] != "u-approver" {
		t.Fatal("missing confirmedBy")
	}

	// 已确认内容不能被批注覆盖。
	blocked := do(t, h, http.MethodPost, "/api/v1/words/"+wordID+"/annotate", "u-annotator",
		map[string]string{"annotation": "overwrite"})
	if blocked.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", blocked.Code)
	}

	// 非法候选被拒绝。
	other := decode[[]map[string]interface{}](t,
		do(t, h, http.MethodGet, "/api/v1/pages/page-scribble/pending", "u-approver", nil))
	if len(other) == 0 {
		t.Fatal("expected remaining pending words")
	}
	bad := do(t, h, http.MethodPost, "/api/v1/words/"+other[0]["id"].(string)+"/confirm",
		"u-approver", map[string]string{"candidate": "not-a-candidate"})
	if bad.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", bad.Code)
	}
}

func TestStageAdvanceAndIdempotentSeed(t *testing.T) {
	h := newServer(t)
	do(t, h, http.MethodPost, "/api/v1/mock/seed", "u-admin", nil)

	do(t, h, http.MethodPost, "/api/v1/pages/page-mixed/advance", "u-approver", nil)
	page := decode[map[string]interface{}](t,
		do(t, h, http.MethodPost, "/api/v1/pages/page-mixed/advance", "u-approver", nil))
	if page["stage"] != "word_confirmation" {
		t.Fatalf("unexpected stage %v", page["stage"])
	}

	// 重复播种只补词条，不重建页面，且确认状态保留。
	rec := do(t, h, http.MethodPost, "/api/v1/mock/seed", "u-admin", nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("reseed: %d", rec.Code)
	}
	again := decode[map[string]interface{}](t, do(t, h, http.MethodGet, "/api/v1/pages/page-mixed", "u-admin", nil))
	againPage := again["page"].(map[string]interface{})
	if againPage["stage"] != "word_confirmation" {
		t.Fatalf("stage must be preserved across reseed: %v", againPage["stage"])
	}

	// viewer 无法推进阶段。
	if rec := do(t, h, http.MethodPost, "/api/v1/pages/page-mixed/advance", "u-viewer", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestManualWordAndFailureLifecycle(t *testing.T) {
	h := newServer(t)
	do(t, h, http.MethodPost, "/api/v1/mock/seed", "u-admin", nil)

	manual := do(t, h, http.MethodPost, "/api/v1/pages/page-scribble/manual-words", "u-annotator",
		map[string]interface{}{"value": "补录", "bbox": map[string]int{"x": 1, "y": 2, "width": 30, "height": 20}})
	if manual.Code != http.StatusCreated {
		t.Fatalf("manual: %d %s", manual.Code, manual.Body.String())
	}

	failures := decode[[]map[string]interface{}](t, do(t, h, http.MethodGet, "/api/v1/failures", "u-annotator", nil))
	if len(failures) == 0 {
		t.Fatal("expected failure records")
	}
	fid := failures[0]["id"].(string)
	handled := do(t, h, http.MethodPost, "/api/v1/failures/"+fid+"/handle", "u-annotator",
		map[string]string{"status": "resolved"})
	if handled.Code != http.StatusOK {
		t.Fatalf("handle failure: %d", handled.Code)
	}

	// viewer 无权查看失败记录与审计。
	if rec := do(t, h, http.MethodGet, "/api/v1/failures", "u-viewer", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
	if rec := do(t, h, http.MethodGet, "/api/v1/audit", "u-approver", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("audit admin-only, got %d", rec.Code)
	}
	audit := do(t, h, http.MethodGet, "/api/v1/audit", "u-admin", nil)
	if audit.Code != http.StatusOK {
		t.Fatalf("audit: %d", audit.Code)
	}
}

func TestRoleResolution(t *testing.T) {
	u, err := auth.Resolve("u-approver")
	if err != nil || u.Role != auth.RoleApprover {
		t.Fatalf("unexpected user %+v err %v", u, err)
	}
}
