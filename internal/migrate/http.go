package migrate

import (
	"encoding/json"
	"log"
	"net/http"
)

// HTTPServer 是迁移编排服务的 HTTP 入口（仅标准库）。
type HTTPServer struct {
	svc *Service
	mux *http.ServeMux
}

// NewHTTPServer 注册全部路由。
func NewHTTPServer(svc *Service) *HTTPServer {
	s := &HTTPServer{svc: svc, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.HandleFunc("GET /api/v1/plan", s.handlePlan)
	s.mux.HandleFunc("POST /api/v1/runs", s.handleRun)
	s.mux.HandleFunc("GET /api/v1/receipt", s.handleReceipt)
	s.mux.HandleFunc("GET /api/v1/batches", s.handleBatches)
	s.mux.HandleFunc("GET /api/v1/state", s.handleState)
	s.mux.HandleFunc("GET /api/v1/mock/builds", s.handleBuilds)
	s.mux.HandleFunc("POST /api/v1/rollback", s.handleRollback)
	s.mux.HandleFunc("POST /api/v1/confirmations", s.handleConfirm)
	return s
}

// Handler 返回 http.Handler。
func (s *HTTPServer) Handler() http.Handler { return s.mux }

func (s *HTTPServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "repomigrate"})
}

func (s *HTTPServer) handlePlan(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.ComputePlan())
}

func (s *HTTPServer) handleRun(w http.ResponseWriter, r *http.Request) {
	receipt, err := s.svc.Run()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	log.Printf("迁移运行完成 run=%s receipt=%s status=%s blockers=%d", receipt.RunID, receipt.ID, receipt.Status, receipt.Summary.Blockers)
	writeJSON(w, http.StatusOK, receipt)
}

func (s *HTTPServer) handleReceipt(w http.ResponseWriter, r *http.Request) {
	receipt, err := s.svc.Archiver().LoadLatestReceipt()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if receipt == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "尚无运行回执，请先 POST /api/v1/runs"})
		return
	}
	writeJSON(w, http.StatusOK, receipt)
}

func (s *HTTPServer) handleBatches(w http.ResponseWriter, r *http.Request) {
	files, err := s.svc.Archiver().ListBatchFiles()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	receipt, _ := s.svc.Archiver().LoadLatestReceipt()
	var batches any
	if receipt != nil {
		batches = receipt.Batches
	} else {
		batches = []*BatchRecord{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"batchFiles": files, "batches": batches})
}

func (s *HTTPServer) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"runId": s.svc.Manifest().RunID, "versions": s.svc.SnapshotState()})
}

func (s *HTTPServer) handleBuilds(w http.ResponseWriter, r *http.Request) {
	s.svc.mu.Lock()
	builds := make([]BuildResult, 0, len(s.svc.builds.byKey))
	for _, b := range s.svc.builds.byKey {
		builds = append(builds, *b)
	}
	s.svc.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"source": "local-mock", "builds": builds})
}

func (s *HTTPServer) handleRollback(w http.ResponseWriter, r *http.Request) {
	var req RollbackRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, errInvalidJSON(err))
		return
	}
	rec, err := s.svc.Rollback(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

type confirmRequest struct {
	Repo        string `json:"repo"`
	ForUpstream string `json:"forUpstream"`
	ForVersion  string `json:"forVersion"`
	Confirmed   bool   `json:"confirmed"`
	By          string `json:"by"`
	Note        string `json:"note"`
}

func (s *HTTPServer) handleConfirm(w http.ResponseWriter, r *http.Request) {
	var req confirmRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, errInvalidJSON(err))
		return
	}
	if req.Repo == "" || req.ForUpstream == "" || req.ForVersion == "" {
		writeError(w, http.StatusBadRequest, errInvalidJSONStr("repo/forUpstream/forVersion 不能为空"))
		return
	}
	c, err := s.svc.Confirm(req.Repo, req.ForUpstream, req.ForVersion, req.Confirmed, req.By, req.Note)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

type simpleErr string

func (e simpleErr) Error() string { return string(e) }

func errInvalidJSON(err error) error     { return simpleErr("请求体不是合法 JSON: " + err.Error()) }
func errInvalidJSONStr(msg string) error { return simpleErr(msg) }
