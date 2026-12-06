package migrate

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

// writeTempScenario 在临时目录写出一套最小场景并返回服务配置。
func writeTempScenario(t *testing.T, m *Manifest, builds *BuildFile, confs *ConfirmationFile) Config {
	t.Helper()
	dir := t.TempDir()
	if m.MockBuilds == "" {
		m.MockBuilds = "builds.json"
	}
	if m.Confirmations == "" {
		m.Confirmations = "confirmations.json"
	}
	if err := WriteJSONAtomic(filepath.Join(dir, "scenario.json"), m); err != nil {
		t.Fatal(err)
	}
	if err := WriteJSONAtomic(filepath.Join(dir, "builds.json"), builds); err != nil {
		t.Fatal(err)
	}
	if err := WriteJSONAtomic(filepath.Join(dir, "confirmations.json"), confs); err != nil {
		t.Fatal(err)
	}
	return Config{
		ManifestPath:       filepath.Join(dir, "scenario.json"),
		ArchiveDir:         filepath.Join(dir, "archive"),
		StatePath:          filepath.Join(dir, "data", "state.json"),
		ConfirmOverlayPath: filepath.Join(dir, "data", "confirmations.json"),
	}
}

func happyManifest() *Manifest {
	return &Manifest{
		RunID: "happy-001", Title: "全成功链路",
		Repositories: []Repository{
			{
				ID: "base/lib", Name: "基础库", CurrentVersion: "v1.0.0", TargetVersion: "v1.1.0",
				Releases: []Release{{Version: "v1.0.0", Published: true}, {Version: "v1.1.0", Published: true}},
			},
			{
				ID: "app/svc", Name: "应用服务", CurrentVersion: "v2.0.0", TargetVersion: "v2.1.0",
				DependsOn: []string{"base/lib"},
				Releases: []Release{
					{Version: "v2.0.0", Published: true, Requires: []Constraint{{Repo: "base/lib", Require: ">= v1.0.0"}}},
					{Version: "v2.1.0", Published: true, Requires: []Constraint{{Repo: "base/lib", Require: ">= v1.1.0"}}},
				},
			},
		},
	}
}

func successBuilds() *BuildFile {
	return &BuildFile{Builds: []BuildResult{
		{Repo: "base/lib", Version: "v1.1.0", Result: BuildSuccess, BuildID: "b-base", Tests: &TestSummary{Total: 10, Passed: 10}},
		{Repo: "app/svc", Version: "v2.1.0", Result: BuildSuccess, BuildID: "b-app", Tests: &TestSummary{Total: 20, Passed: 20}},
	}}
}

func TestHappyPathAllBatchesSucceed(t *testing.T) {
	cfg := writeTempScenario(t, happyManifest(), successBuilds(), &ConfirmationFile{Confirmations: []Confirmation{
		{Repo: "app/svc", ForUpstream: "base/lib", ForVersion: "v1.1.0", Confirmed: true, ConfirmedBy: "tester"},
	}})
	svc, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := svc.Run()
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Status != "succeeded" {
		t.Fatalf("全成功场景回执状态 = %s, blockers=%+v", receipt.Status, receipt.Blockers)
	}
	if receipt.Summary.Migrated != 2 || receipt.Summary.BatchesSucceeded != 2 || receipt.Summary.Blockers != 0 {
		t.Fatalf("摘要异常: %+v", receipt.Summary)
	}
	state := svc.SnapshotState()
	if state["base/lib"] != "v1.1.0" || state["app/svc"] != "v2.1.0" {
		t.Fatalf("最终状态错误: %v", state)
	}
}

func TestRollbackReverifyMissingBuildRejected(t *testing.T) {
	m := &Manifest{RunID: "rb-missing", Repositories: []Repository{{
		ID: "solo/svc", Name: "单仓库", CurrentVersion: "v1.0.0", TargetVersion: "v1.1.0",
		Releases: []Release{{Version: "v1.0.0", Published: true}, {Version: "v1.1.0", Published: true}},
	}}}
	cfg := writeTempScenario(t, m, &BuildFile{Builds: []BuildResult{
		{Repo: "solo/svc", Version: "v1.1.0", Result: BuildSuccess, BuildID: "b-new"},
	}}, &ConfirmationFile{})
	svc, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Run(); err != nil {
		t.Fatal(err)
	}
	rec, err := svc.Rollback(RollbackRequest{Repo: "solo/svc", ToVersion: "v1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	if rec.Status != StatusRollbackRejected || !hasBlockerCode(rec.Blockers, CodeRollbackReverifyFailed) {
		t.Fatalf("缺少回退构建证据应 rejected: %+v", rec)
	}
	if got := svc.SnapshotState()["solo/svc"]; got != "v1.1.0" {
		t.Fatalf("校验失败必须保留当前版本, got %s", got)
	}

	rec2, err := svc.Rollback(RollbackRequest{Repo: "solo/svc", ToVersion: "v9.9.9"})
	if err != nil {
		t.Fatal(err)
	}
	if rec2.Status != StatusRollbackRejected || !hasBlockerCode(rec2.Blockers, CodeRollbackPointMissing) {
		t.Fatalf("未发布版本回退应 rejected: %+v", rec2)
	}
}

func TestHTTPEndpoints(t *testing.T) {
	svc := canonicalService(t)
	srv := NewHTTPServer(svc)
	serve := func(method, path, body string) (*httptest.ResponseRecorder, map[string]any) {
		var r *http.Request
		if body != "" {
			r = httptest.NewRequest(method, path, bytes.NewBufferString(body))
			r.Header.Set("Content-Type", "application/json")
		} else {
			r = httptest.NewRequest(method, path, nil)
		}
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, r)
		var parsed map[string]any
		if rec.Body.Len() > 0 {
			_ = json.Unmarshal(rec.Body.Bytes(), &parsed)
		}
		return rec, parsed
	}

	rec, body := serve("GET", "/healthz", "")
	if rec.Code != http.StatusOK || body["status"] != "ok" {
		t.Fatalf("healthz = %d %v", rec.Code, body)
	}
	rec, planBody := serve("GET", "/api/v1/plan", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("plan 状态码 = %d: %s", rec.Code, rec.Body.String())
	}
	if batches, _ := planBody["batches"].([]any); len(batches) != 3 {
		t.Fatalf("plan 批次数 = %v", planBody["batches"])
	}

	rec, runBody := serve("POST", "/api/v1/runs", "{}")
	if rec.Code != http.StatusOK {
		t.Fatalf("run 状态码 = %d: %s", rec.Code, rec.Body.String())
	}
	if runBody["status"] != "partial" {
		t.Fatalf("run 回执状态 = %v", runBody["status"])
	}

	rec, stateBody := serve("GET", "/api/v1/state", "")
	if rec.Code != http.StatusOK || stateBody["versions"] == nil {
		t.Fatalf("state = %d %s", rec.Code, rec.Body.String())
	}

	rec, rbBody := serve("POST", "/api/v1/rollback", `{"repo":"auth/token","toVersion":"v2.0.1","operator":"http-test"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("rollback 状态码 = %d: %s", rec.Code, rec.Body.String())
	}
	if rbBody["status"] != StatusRollbackHeld {
		t.Fatalf("首次回退应 held, got %v", rbBody["status"])
	}

	rec, confBody := serve("POST", "/api/v1/confirmations",
		`{"repo":"edge/gateway","forUpstream":"auth/token","forVersion":"v2.0.1","confirmed":true,"by":"http-test"}`)
	if rec.Code != http.StatusOK || confBody["confirmed"] != true {
		t.Fatalf("confirm = %d %s", rec.Code, rec.Body.String())
	}
	rec, rbOK := serve("POST", "/api/v1/rollback", `{"repo":"auth/token","toVersion":"v2.0.1"}`)
	if rec.Code != http.StatusOK || rbOK["status"] != StatusRollbackSucceeded {
		t.Fatalf("补确认后回退应 succeeded: %d %s", rec.Code, rec.Body.String())
	}

	rec, receiptBody := serve("GET", "/api/v1/receipt", "")
	if rec.Code != http.StatusOK || receiptBody["runId"] != "mig-20261207-0041" {
		t.Fatalf("receipt = %d %s", rec.Code, rec.Body.String())
	}
	rec, batchesBody := serve("GET", "/api/v1/batches", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("batches = %d", rec.Code)
	}
	if files, _ := batchesBody["batchFiles"].([]any); len(files) != 3 {
		t.Fatalf("批次执行归档文件数 = %v, want 3", batchesBody["batchFiles"])
	}
	rec, buildsBody := serve("GET", "/api/v1/mock/builds", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("builds = %d", rec.Code)
	}
	if builds, _ := buildsBody["builds"].([]any); len(builds) != 9 {
		t.Fatalf("mock 构建记录数 = %v, want 9", len(builds))
	}

	rec, _ = serve("POST", "/api/v1/rollback", "{not-json")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400, got %d", rec.Code)
	}
	rec, _ = serve("POST", "/api/v1/confirmations", `{"repo":"x"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("缺少字段应 400, got %d", rec.Code)
	}
}
