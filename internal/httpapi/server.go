// Package httpapi exposes the review batch service over a versioned HTTP API.
// All routes live under /api/v1 so future, independently mergeable interface
// revisions can be served side by side.
package httpapi

import (
	"encoding/json"
	"net/http"

	"reviewbatch/internal/graph"
)

// Server wires the graph service to HTTP handlers.
type Server struct {
	svc *graph.Service
	mux *http.ServeMux
}

// NewServer builds the v1 router.
func NewServer(svc *graph.Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.routes()
	return s
}

// Handler returns the root handler, ready for http.Server or tests.
func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes() {
	v1 := http.NewServeMux()
	prefix := "/api/v1"
	v1.HandleFunc("GET "+prefix+"/health", s.health)

	v1.HandleFunc("POST "+prefix+"/mock/commits", s.addMockCommit)
	v1.HandleFunc("POST "+prefix+"/mock/commits/{sha}/rebase", s.rebaseMock)

	v1.HandleFunc("POST "+prefix+"/commits", s.registerCommit)
	v1.HandleFunc("GET "+prefix+"/commits", s.listCommits)
	v1.HandleFunc("GET "+prefix+"/commits/{id}", s.getCommit)
	v1.HandleFunc("POST "+prefix+"/commits/{id}/withdraw", s.withdrawCommit)
	v1.HandleFunc("POST "+prefix+"/commits/{id}/rebase", s.rebaseCommit)
	v1.HandleFunc("POST "+prefix+"/commits/{id}/requeue", s.requeueCommit)

	v1.HandleFunc("POST "+prefix+"/reviews/plan", s.planReviews)
	v1.HandleFunc("GET "+prefix+"/reviews", s.listReviews)

	v1.HandleFunc("POST "+prefix+"/batches", s.createBatch)
	v1.HandleFunc("GET "+prefix+"/batches", s.listBatches)
	v1.HandleFunc("GET "+prefix+"/batches/{no}", s.getBatch)
	v1.HandleFunc("POST "+prefix+"/batches/{no}/merge", s.mergeBatch)

	v1.HandleFunc("GET "+prefix+"/archive/rollbacks", s.listRollbacks)
	v1.HandleFunc("GET "+prefix+"/archive/adjustments", s.listAdjustments)

	s.mux.Handle(prefix+"/", v1)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "api": "v1"})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(body)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(r *http.Request, v any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}
