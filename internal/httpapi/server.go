// Package httpapi exposes the review-gated memory service over HTTP.
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"runtime/debug"

	"memoryreview/internal/domain"
	"memoryreview/internal/service"
)

// Response is the common envelope for successful and failed requests.
type Response struct {
	ServiceVersion string `json:"service_version"`
	GoVersion      string `json:"go_version"`
	SchemaVersion  int    `json:"schema_version"`
	Status         string `json:"status"`
	Detail         string `json:"detail,omitempty"`
	Data           any    `json:"data,omitempty"`
}

// Server wires service methods onto standard-library routes.
type Server struct {
	service *service.Service
}

// New constructs an HTTP server around a memory review service.
func New(svc *service.Service) *Server {
	return &Server{service: svc}
}

// Handler returns the complete route table.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /", s.handleIndex)
	for _, prefix := range []string{"/api/v1", "/v1"} {
		s.register(mux, prefix)
	}
	return mux
}

func (s *Server) register(mux *http.ServeMux, prefix string) {
	mux.HandleFunc("GET "+prefix+"/reviews", s.handleReviews)
	mux.HandleFunc("GET "+prefix+"/reviews/{id}", s.handleReview)
	mux.HandleFunc("GET "+prefix+"/candidates", s.handleReviews)
	mux.HandleFunc("POST "+prefix+"/candidates", s.handleSubmitCandidate)
	mux.HandleFunc("POST "+prefix+"/preferences", s.handleSubmitCandidate)
	mux.HandleFunc("POST "+prefix+"/preferences/candidates", s.handleSubmitCandidate)
	mux.HandleFunc("POST "+prefix+"/reviews/{id}/decision", s.handleDecision)
	mux.HandleFunc("POST "+prefix+"/reviews/{id}/approve", s.handleApprove)
	mux.HandleFunc("POST "+prefix+"/reviews/{id}/reject", s.handleReject)
	mux.HandleFunc("GET "+prefix+"/review-records", s.handleReviewRecords)
	mux.HandleFunc("GET "+prefix+"/memories", s.handleMemories)
	mux.HandleFunc("GET "+prefix+"/memories/{user}/{key}", s.handleMemory)
	mux.HandleFunc("GET "+prefix+"/quarantine", s.handleQuarantines)
	mux.HandleFunc("GET "+prefix+"/quarantines", s.handleQuarantines)
	mux.HandleFunc("GET "+prefix+"/quarantine/{id}", s.handleQuarantine)
	mux.HandleFunc("GET "+prefix+"/quarantines/{id}", s.handleQuarantine)
	mux.HandleFunc("POST "+prefix+"/quarantine/{id}/verify", s.handleVerifyQuarantine)
	mux.HandleFunc("POST "+prefix+"/quarantines/{id}/verify", s.handleVerifyQuarantine)
	mux.HandleFunc("GET "+prefix+"/archive", s.handleArchive)
	mux.HandleFunc("GET "+prefix+"/events", s.handleEvents)
	mux.HandleFunc("GET "+prefix+"/mock/preferences", s.handleMockPreferences)
	mux.HandleFunc("POST "+prefix+"/mock/preferences/ingest", s.handleMockIngest)
	mux.HandleFunc("POST "+prefix+"/mock/ingest", s.handleMockIngest)
}

func (s *Server) handleIndex(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, "ok", "review-gated long-term memory service", map[string]any{
		"service":       "memoryreview",
		"version":       service.ServiceVersion,
		"review_gate":   true,
		"api_version":   "v1",
		"health":        "/healthz",
		"documentation": "README.md",
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	statePath, archivePath := s.service.DataPaths()
	writeJSON(w, http.StatusOK, "ok", "service healthy", map[string]any{
		"state_path":   statePath,
		"archive_path": archivePath,
	})
}

func writeJSON(w http.ResponseWriter, code int, status, detail string, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(Response{
		ServiceVersion: service.ServiceVersion,
		GoVersion:      goVersion(),
		SchemaVersion:  domain.SchemaVersion,
		Status:         status,
		Detail:         detail,
		Data:           data,
	})
}

func writeError(w http.ResponseWriter, err error, data any) {
	code := http.StatusInternalServerError
	status := "error"
	switch {
	case errors.Is(err, service.ErrInvalid):
		code = http.StatusBadRequest
		status = "invalid"
	case errors.Is(err, service.ErrNotFound):
		code = http.StatusNotFound
		status = "not_found"
	case errors.Is(err, service.ErrConflict):
		code = http.StatusConflict
		status = "conflict"
	}
	writeJSON(w, code, status, err.Error(), data)
}

func goVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.GoVersion != "" {
		return info.GoVersion
	}
	return "unknown"
}
