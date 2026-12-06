// Package httpapi 用标准库 net/http 暴露变异测试分诊服务。
package httpapi

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"mutriage/internal/service"
	"mutriage/internal/triage"
)

// Server 持有服务依赖与路由。
type Server struct {
	svc *service.Service
	mux *http.ServeMux
	log *log.Logger
}

// New 构建路由完整的 HTTP 服务。
func New(svc *service.Service, logger *log.Logger) *Server {
	if logger == nil {
		logger = log.Default()
	}
	s := &Server{svc: svc, mux: http.NewServeMux(), log: logger}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	mux := s.mux
	mux.HandleFunc("GET /api/health", s.health)

	mux.HandleFunc("GET /api/changes", s.listChanges)
	mux.HandleFunc("POST /api/changes", s.registerChange)

	mux.HandleFunc("GET /api/mutants", s.listMutants)
	mux.HandleFunc("POST /api/mutants", s.addMutant)
	mux.HandleFunc("GET /api/mutants/{id}/history", s.mutationHistory)

	mux.HandleFunc("POST /api/runs", s.startRun)
	mux.HandleFunc("GET /api/runs/latest", s.latestRun)
	mux.HandleFunc("POST /api/runs/{number}/mutants", s.runMutant)
	mux.HandleFunc("POST /api/runs/{number}/all", s.runAll)

	mux.HandleFunc("POST /api/coverage", s.recordCoverage)
	mux.HandleFunc("GET /api/coverage", s.coverageHistory)
	mux.HandleFunc("GET /api/uncovered", s.listUncovered)
	mux.HandleFunc("POST /api/uncovered/{id}/state", s.setUncoveredState)

	mux.HandleFunc("GET /api/weak-areas", s.weakAreas)

	mux.HandleFunc("GET /api/triage", s.listTriage)
	mux.HandleFunc("POST /api/triage/{mutantId}/open", s.openTriage)
	mux.HandleFunc("GET /api/triage/{mutantId}", s.getTriage)
	mux.HandleFunc("POST /api/triage/{mutantId}/ignore", s.ignoreTriage)
	mux.HandleFunc("POST /api/triage/{mutantId}/fix", s.fixTriage)
	mux.HandleFunc("POST /api/triage/{mutantId}/accept", s.acceptTriage)
	mux.HandleFunc("POST /api/triage/{mutantId}/archive", s.archiveTriage)

	mux.HandleFunc("GET /api/archive", s.getArchive)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// mapError 把领域错误映射为合适的 HTTP 状态码。
func mapError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrNotFound), errors.Is(err, triage.ErrRecordNotFound):
		writeError(w, http.StatusNotFound, err)
	case errors.Is(err, triage.ErrAlreadyArchived),
		errors.Is(err, triage.ErrInvalidTransition),
		errors.Is(err, triage.ErrKilledMutant):
		writeError(w, http.StatusConflict, err)
	case errors.Is(err, triage.ErrReasonRequired),
		errors.Is(err, triage.ErrTestVersionRequired),
		errors.Is(err, triage.ErrVersionMismatch),
		errors.Is(err, triage.ErrNotRun):
		writeError(w, http.StatusUnprocessableEntity, err)
	default:
		writeError(w, http.StatusBadRequest, err)
	}
}
