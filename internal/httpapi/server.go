// Package httpapi exposes the memory merge service over a small JSON HTTP API
// built only on the Go standard library (net/http method patterns, Go 1.22+).
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"memorymerge/internal/memory"
)

// Server bundles the service and HTTP configuration.
type Server struct {
	svc    *memory.Service
	addr   string
	http   *http.Server
	logger *slog.Logger
}

// NewServer creates an HTTP server for svc listening on addr.
func NewServer(svc *memory.Service, addr string) *Server {
	if addr == "" {
		addr = ":8080"
	}
	s := &Server{
		svc:    svc,
		addr:   addr,
		logger: slog.Default(),
	}
	s.http = &http.Server{
		Addr:              addr,
		Handler:           s.routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	return s
}

// Handler returns the configured handler (used by tests).
func (s *Server) Handler() http.Handler { return s.http.Handler }

// Run starts serving until the server stops.
func (s *Server) Run() error {
	s.logger.Info("memorymerge http server starting", "addr", s.addr)
	return s.http.ListenAndServe()
}

// Shutdown gracefully stops the server.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.http.Shutdown(ctx)
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /v1/stats", s.handleStats)

	mux.HandleFunc("POST /v1/ingest", s.handleIngest)

	mux.HandleFunc("GET /v1/sessions", s.handleListSessions)
	mux.HandleFunc("DELETE /v1/sessions/{id}", s.handleDeleteSession)

	mux.HandleFunc("GET /v1/memories", s.handleListMemories)
	mux.HandleFunc("GET /v1/memories/{id}", s.handleGetMemory)

	mux.HandleFunc("GET /v1/conflicts", s.handleListConflicts)
	mux.HandleFunc("GET /v1/conflicts/{id}", s.handleGetConflict)

	mux.HandleFunc("GET /v1/operations", s.handleListOperations)
	mux.HandleFunc("POST /v1/operations/prepare", s.handlePrepareOperation)
	mux.HandleFunc("GET /v1/operations/{id}", s.handleGetOperation)
	mux.HandleFunc("POST /v1/operations/{id}/confirm", s.handleConfirmOperation)
	mux.HandleFunc("POST /v1/operations/{id}/cancel", s.handleCancelOperation)

	mux.HandleFunc("POST /v1/snapshots", s.handleCreateSnapshot)
	mux.HandleFunc("GET /v1/history", s.handleListHistory)
	mux.HandleFunc("GET /v1/failures", s.handleListFailures)

	return s.logging(mux)
}

// logging is a minimal request logger.
func (s *Server) logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		s.logger.Info("http", "method", r.Method, "path", r.URL.Path,
			"status", rec.status, "ms", time.Since(start).Milliseconds())
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}
