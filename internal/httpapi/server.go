// Package httpapi exposes the commit-message service over HTTP using
// only the Go 1.24 standard library ServeMux method-aware patterns.
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"commitd/internal/commit"
)

type Server struct {
	svc *commit.Service
	mux *http.ServeMux
}

func New(svc *commit.Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.health)

	s.mux.HandleFunc("POST /changes/refresh", s.refreshChanges)
	s.mux.HandleFunc("GET /changes", s.listChanges)

	s.mux.HandleFunc("POST /candidates", s.generateCandidates)
	s.mux.HandleFunc("GET /candidates", s.listCandidates)

	s.mux.HandleFunc("POST /proposals", s.createProposal)
	s.mux.HandleFunc("GET /proposals", s.listProposals)
	s.mux.HandleFunc("GET /proposals/{id}", s.getProposal)
	s.mux.HandleFunc("PUT /proposals/{id}/segments/{seg}", s.editSegment)
	s.mux.HandleFunc("GET /proposals/{id}/segments/{seg}/history", s.segmentHistory)
	s.mux.HandleFunc("POST /proposals/{id}/reviews", s.submitReview)
	s.mux.HandleFunc("GET /proposals/{id}/reviews", s.reviewTrail)
	s.mux.HandleFunc("POST /proposals/{id}/archive", s.archive)

	s.mux.HandleFunc("POST /merges", s.merge)
	s.mux.HandleFunc("GET /merges/{id}", s.getMerged)
	s.mux.HandleFunc("GET /merges/{id}/verify", s.verifyMerged)

	s.mux.HandleFunc("GET /archive", s.getArchive)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	writeJSON(w, errorStatus(err), map[string]string{"error": err.Error()})
}

func errorStatus(err error) int {
	switch {
	case errors.Is(err, commit.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, commit.ErrConflict):
		return http.StatusConflict
	default:
		return http.StatusBadRequest
	}
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}
