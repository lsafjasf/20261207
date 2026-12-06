// Package httpapi exposes the engine as a Go 1.24 standard-library HTTP
// service. Routing uses the method-pattern ServeMux added in Go 1.22; no
// third-party dependencies are used.
package httpapi

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/lsafjasf/20261207/internal/engine"
)

// Server wraps the engine and HTTP mux.
type Server struct {
	eng *engine.Engine
	log *slog.Logger
}

// New creates an HTTP server for the engine.
func New(eng *engine.Engine, log *slog.Logger) *Server {
	if log == nil {
		log = slog.Default()
	}
	return &Server{eng: eng, log: log}
}

// Handler builds the routed handler with request logging.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /api", s.handleIndex)

	mux.HandleFunc("GET /api/graph", s.handleGraph)
	mux.HandleFunc("GET /api/objects", s.handleObjects)
	mux.HandleFunc("GET /api/objects/{id}", s.handleObject)
	mux.HandleFunc("GET /api/preferences", s.handlePreferences)

	mux.HandleFunc("POST /api/scenario/seed", s.handleSeed)
	mux.HandleFunc("POST /api/preferences/correct", s.handleCorrect)

	mux.HandleFunc("GET /api/queue", s.handleQueue)
	mux.HandleFunc("POST /api/queue/retry", s.handleRetryOne)
	mux.HandleFunc("POST /api/queue/retry-all", s.handleRetryAll)

	mux.HandleFunc("GET /api/corrections", s.handleCorrections)
	mux.HandleFunc("GET /api/locks", s.handleLocks)
	mux.HandleFunc("POST /api/locks", s.handleAcquireLock)
	mux.HandleFunc("POST /api/locks/{id}/release", s.handleReleaseLock)
	mux.HandleFunc("POST /api/locks/{id}/renew", s.handleRenewLock)

	mux.HandleFunc("GET /api/rollbacks", s.handleRollbacks)
	mux.HandleFunc("POST /api/rollbacks/{id}/execute", s.handleRollback)

	mux.HandleFunc("GET /api/history", s.handleHistory)
	mux.HandleFunc("GET /api/reports", s.handleReports)
	mux.HandleFunc("POST /api/mock/faults", s.handleMockFault)

	return s.logging(mux)
}

// ListenAndServe starts the HTTP server on addr.
func (s *Server) ListenAndServe(addr string) error {
	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	s.log.Info("preference impact service listening", "addr", addr)
	return httpSrv.ListenAndServe()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (s *Server) logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		s.log.Info("http", "method", r.Method, "path", r.URL.Path,
			"status", rec.status, "duration_ms", time.Since(start).Milliseconds())
	})
}
