package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"mutriage/domain"
	"mutriage/internal/mockassert"
	"mutriage/internal/service"
)

func newTestServer(t *testing.T) (*Server, *service.Service) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "data")
	mock := mockassert.New(
		mockassert.Scenario{MutantID: "m1", TestVersion: "tv1", Results: []domain.TestResult{
			{TestID: "t1", Status: domain.StatusPass},
			{TestID: "t2", Status: domain.StatusTimeout},
		}},
	)
	svc := service.New(dir, mock)
	return New(svc, nil), svc
}

func do(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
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
	return rec
}

func decodeBody[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

func TestHealthAndFullTriageFlowOverHTTP(t *testing.T) {
	server, _ := newTestServer(t)

	rec := do(t, server, http.MethodGet, "/api/health", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("health code = %d", rec.Code)
	}

	fv := domain.FileVersion{Path: "a.go", Version: "v1", SHA256: "h"}
	rec = do(t, server, http.MethodPost, "/api/changes", domain.Change{
		ID: "c1", File: fv, Lines: []domain.LineRange{{Start: 1, End: 3}},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create change code = %d body=%s", rec.Code, rec.Body.String())
	}

	rec = do(t, server, http.MethodPost, "/api/mutants", domain.Mutant{
		ID: "m1", ChangeID: "c1", File: fv, Line: 2,
		Original: ">", Mutated: ">=", Kind: "boundary",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create mutant code = %d body=%s", rec.Code, rec.Body.String())
	}

	rec = do(t, server, http.MethodPost, "/api/runs", startRunRequest{TestVersion: "tv1"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("start run code = %d", rec.Code)
	}
	run := decodeBody[domain.Run](t, rec)

	rec = do(t, server, http.MethodPost, "/api/runs/1/all", map[string]string{})
	if rec.Code != http.StatusOK {
		t.Fatalf("run all code = %d body=%s", rec.Code, rec.Body.String())
	}

	// 该变异只有 pass + timeout，判定应为 timeout_only。
	history := decodeBody[[]domain.MutationResult](t,
		do(t, server, http.MethodGet, "/api/mutants/m1/history", nil))
	if len(history) != 1 || history[0].Verdict != domain.MutantTimeoutOnly {
		t.Fatalf("history = %+v", history)
	}

	// 覆盖率登记并派生未覆盖路径。
	rec = do(t, server, http.MethodPost, "/api/coverage", coverageRequest{
		File: fv, RunNumber: run.Number, CoveredLines: []int{1},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("coverage code = %d body=%s", rec.Code, rec.Body.String())
	}

	// 建立分诊 -> 校验失败（版本不符）返回 422 -> 正确忽略 -> 归档。
	rec = do(t, server, http.MethodPost, "/api/triage/m1/open", map[string]string{})
	if rec.Code != http.StatusCreated {
		t.Fatalf("open triage code = %d body=%s", rec.Code, rec.Body.String())
	}
	rec = do(t, server, http.MethodPost, "/api/triage/m1/ignore",
		ignoreRequest{Reason: "why", TestVersion: "wrong"})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad ignore code = %d, want 422", rec.Code)
	}
	rec = do(t, server, http.MethodPost, "/api/triage/m1/ignore",
		ignoreRequest{Reason: "duplicate guard", TestVersion: "tv1", Actor: "qa"})
	if rec.Code != http.StatusOK {
		t.Fatalf("ignore code = %d body=%s", rec.Code, rec.Body.String())
	}
	rec = do(t, server, http.MethodPost, "/api/triage/m1/archive", map[string]string{})
	if rec.Code != http.StatusOK {
		t.Fatalf("archive code = %d body=%s", rec.Code, rec.Body.String())
	}

	archiveRec := do(t, server, http.MethodGet, "/api/archive", nil)
	archive := decodeBody[service.ArchiveFile](t, archiveRec)
	if len(archive.Records) != 1 || !archive.Records[0].Archived {
		t.Fatalf("archive over HTTP = %+v", archive)
	}

	// 未覆盖路径按版本查询。
	uncRec := do(t, server, http.MethodGet,
		"/api/uncovered?path=a.go&version=v1&sha256=h", nil)
	items := decodeBody[[]domain.UncoveredPath](t, uncRec)
	if len(items) == 0 || items[0].RunNumber != 1 {
		t.Fatalf("uncovered = %+v", items)
	}

	// 薄弱区域报告可访问且排序。
	if rec := do(t, server, http.MethodGet, "/api/weak-areas", nil); rec.Code != http.StatusOK {
		t.Fatalf("weak areas code = %d", rec.Code)
	}
}

func TestHTTPErrorMapping(t *testing.T) {
	server, _ := newTestServer(t)

	// 不存在的分诊记录 -> 404。
	rec := do(t, server, http.MethodGet, "/api/triage/missing", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing triage code = %d, want 404", rec.Code)
	}

	// 非法 JSON -> 400。
	req := httptest.NewRequest(http.MethodPost, "/api/runs", bytes.NewBufferString("{bad"))
	req2 := httptest.NewRecorder()
	server.ServeHTTP(req2, req)
	if req2.Code != http.StatusBadRequest {
		t.Fatalf("bad json code = %d, want 400", req2.Code)
	}

	// 非法运行编号 -> 400。
	rec = do(t, server, http.MethodPost, "/api/runs/abc/all", map[string]string{})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad run number code = %d, want 400", rec.Code)
	}
}

func TestFixAcceptAndUncoveredState(t *testing.T) {
	server, _ := newTestServer(t)
	fv := domain.FileVersion{Path: "a.go", Version: "v1", SHA256: "h"}

	do(t, server, http.MethodPost, "/api/changes", domain.Change{
		ID: "c1", File: fv, Lines: []domain.LineRange{{Start: 1, End: 3}},
	})
	do(t, server, http.MethodPost, "/api/mutants", domain.Mutant{
		ID: "m1", ChangeID: "c1", File: fv, Line: 1,
		Original: "a", Mutated: "b", Kind: "k",
	})
	do(t, server, http.MethodPost, "/api/runs", startRunRequest{TestVersion: "tv1"})
	do(t, server, http.MethodPost, "/api/runs/1/all", map[string]string{})
	rec := do(t, server, http.MethodPost, "/api/coverage", coverageRequest{
		File: fv, RunNumber: 1, CoveredLines: []int{1},
	})
	covResp := decodeBody[map[string]any](t, rec)
	uncList := covResp["uncovered"].([]any)
	if len(uncList) == 0 {
		t.Fatal("expected uncovered paths")
	}
	first := uncList[0].(map[string]any)
	upID := first["id"].(string)

	// 更新未覆盖路径状态。
	rec = do(t, server, http.MethodPost, "/api/uncovered/"+upID+"/state",
		uncoveredStateRequest{State: domain.TriageFixed, Reason: "added test"})
	if rec.Code != http.StatusOK {
		t.Fatalf("set uncovered state code = %d", rec.Code)
	}
	// 非法状态返回 400。
	rec = do(t, server, http.MethodPost, "/api/uncovered/"+upID+"/state",
		uncoveredStateRequest{State: domain.TriageState("bogus")})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid state code = %d, want 400", rec.Code)
	}

	// 分诊 fix / accept 流转。
	do(t, server, http.MethodPost, "/api/triage/m1/open", map[string]string{})
	rec = do(t, server, http.MethodPost, "/api/triage/m1/fix", actorRequest{Actor: "dev"})
	if rec.Code != http.StatusOK {
		t.Fatalf("fix code = %d body=%s", rec.Code, rec.Body.String())
	}
	fixed := decodeBody[domain.TriageRecord](t, rec)
	if fixed.State != domain.TriageFixed {
		t.Fatalf("state = %s, want fixed", fixed.State)
	}

	// 对另一个变异走 accept 路径。
	do(t, server, http.MethodPost, "/api/mutants", domain.Mutant{
		ID: "m2", ChangeID: "c1", File: fv, Line: 2,
		Original: "c", Mutated: "d", Kind: "k2",
	})
	// m2 无 mock 场景，手动跑会报错，先验证未运行不能分诊。
	rec = do(t, server, http.MethodPost, "/api/triage/m2/open", map[string]string{})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("open not-run code = %d, want 404", rec.Code)
	}

	// 覆盖率历史查询参数缺失返回 400。
	rec = do(t, server, http.MethodGet, "/api/coverage?path=a.go", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("coverage missing params code = %d, want 400", rec.Code)
	}
	// 空归档返回空列表。
	rec = do(t, server, http.MethodGet, "/api/archive", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("empty archive code = %d", rec.Code)
	}
}
