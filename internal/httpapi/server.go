// Package httpapi exposes the review service over HTTP using only the Go
// standard library.
package httpapi

import (
	"encoding/json"
	"net/http"

	"datasetreview/internal/review"
)

// Server holds the HTTP handlers and their service dependency.
type Server struct {
	svc *review.Service
	mux *http.ServeMux
}

// New constructs the router and registers every route.
func New(svc *review.Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.health)

	s.mux.HandleFunc("GET /api/v1/gaps", s.gaps)
	s.mux.HandleFunc("GET /api/v1/disputes", s.disputes)
	s.mux.HandleFunc("GET /api/v1/samples", s.listSamples)
	s.mux.HandleFunc("GET /api/v1/samples/{id}", s.getSample)
	s.mux.HandleFunc("POST /api/v1/samples/{id}/arbitrate", s.arbitrate)
	s.mux.HandleFunc("POST /api/v1/samples/{id}/sensitive", s.markSensitive)
	s.mux.HandleFunc("POST /api/v1/samples/{id}/recategorize", s.recategorize)
	s.mux.HandleFunc("GET /api/v1/samples/{id}/history", s.history)
	s.mux.HandleFunc("GET /api/v1/samples/{id}/bboxes", s.bboxes)

	s.mux.HandleFunc("GET /api/v1/duplicates", s.duplicates)
	s.mux.HandleFunc("POST /api/v1/duplicates/recluster", s.recluster)

	s.mux.HandleFunc("GET /api/v1/training/export", s.trainingExport)
	s.mux.HandleFunc("GET /api/v1/quarantine", s.quarantine)
}

// Handler returns the rooted HTTP handler.
func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if body == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(body); err != nil {
		http.Error(w, `{"error":"encode response"}`, http.StatusInternalServerError)
	}
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

type errorBody struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorBody{Error: msg})
}
