// Package httpapi exposes the ADR service over HTTP using only the standard
// library's Go 1.24 enhanced ServeMux.
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"adr-service/internal/adr"
)

type Server struct {
	svc *adr.Service
	mux *http.ServeMux
}

func New(svc *adr.Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.health)

	s.mux.HandleFunc("POST /decisions", s.createDecision)
	s.mux.HandleFunc("GET /decisions", s.listDecisions)
	s.mux.HandleFunc("GET /decisions/{id}", s.getDecision)
	s.mux.HandleFunc("PUT /decisions/{id}", s.updateDecision)
	s.mux.HandleFunc("POST /decisions/{id}/rollback", s.rollback)
	s.mux.HandleFunc("POST /decisions/{id}/deprecate", s.deprecate)
	s.mux.HandleFunc("GET /decisions/{id}/history", s.history)
	s.mux.HandleFunc("GET /decisions/{id}/versions/{version}", s.version)
	s.mux.HandleFunc("GET /decisions/{id}/references", s.references)
	s.mux.HandleFunc("GET /decisions/{id}/comparison", s.compare)

	s.mux.HandleFunc("GET /graph", s.graph)

	s.mux.HandleFunc("POST /batches", s.processBatch)
	s.mux.HandleFunc("GET /batches", s.listBatches)
	s.mux.HandleFunc("GET /batches/{id}", s.getBatch)

	s.mux.HandleFunc("POST /operations", s.createOperation)
	s.mux.HandleFunc("GET /operations/{id}", s.getOperation)
	s.mux.HandleFunc("POST /operations/{id}/steps/{step}/run", s.runStep)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func errorStatus(err error) int {
	switch {
	case errors.Is(err, adr.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, adr.ErrDeprecated), errors.Is(err, adr.ErrBadStatus),
		errors.Is(err, adr.ErrBadReference):
		return http.StatusConflict
	default:
		return http.StatusBadRequest
	}
}

func writeError(w http.ResponseWriter, err error) {
	writeJSON(w, errorStatus(err), map[string]string{"error": err.Error()})
}
