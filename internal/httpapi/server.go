// Package httpapi exposes the handoff service over the Go standard library.
package httpapi

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"runtime/debug"

	"handoff-gateway/internal/domain"
	"handoff-gateway/internal/service"
)

const serviceName = "handoff-gateway/1.0"

// Server holds HTTP dependencies.
type Server struct {
	svc *service.Service
}

// New creates an HTTP API server.
func New(svc *service.Service) *Server { return &Server{svc: svc} }

// Handler builds the routed HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("POST /api/v1/handoffs/preview", s.handlePreview)
	mux.HandleFunc("POST /api/v1/handoffs", s.handleCreate)
	mux.HandleFunc("GET /api/v1/handoffs", s.handleListHandoffs)
	mux.HandleFunc("GET /api/v1/handoffs/{id}", s.handleGetHandoff)
	mux.HandleFunc("POST /api/v1/handoffs/{id}/items/{itemID}/confirm", s.handleConfirmItem)
	mux.HandleFunc("POST /api/v1/handoffs/{id}/items/{itemID}/reject", s.handleRejectItem)
	mux.HandleFunc("POST /api/v1/handoffs/{id}/activate", s.handleActivate)
	mux.HandleFunc("POST /api/v1/handoffs/{id}/fail", s.handleFail)
	mux.HandleFunc("POST /api/v1/handoffs/{id}/complete", s.handleComplete)
	mux.HandleFunc("POST /api/v1/handoffs/{id}/revoke", s.handleRevoke)
	mux.HandleFunc("POST /api/v1/recall", s.handleRecall)
	mux.HandleFunc("GET /api/v1/agents", s.handleAgents)
	mux.HandleFunc("GET /api/v1/memories", s.handleMemories)
	mux.HandleFunc("GET /api/v1/authorizations", s.handleGrants)
	mux.HandleFunc("GET /api/v1/leases", s.handleLeases)
	mux.HandleFunc("GET /api/v1/runs", s.handleRuns)
	mux.HandleFunc("GET /api/v1/snapshots", s.handleSnapshots)
	mux.HandleFunc("GET /api/v1/events", s.handleEvents)
	mux.HandleFunc("GET /api/v1/reconcile", s.handleReconcile)
	mux.HandleFunc("POST /api/v1/mock/scenario", s.handleMockScenario)
	return recoverer(requestLogger(mux))
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeData(w, http.StatusOK, map[string]any{
		"service":       serviceName,
		"schemaVersion": domain.SchemaVersion,
		"goVersion":     goVersion(),
	})
}

func goVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.GoVersion != "" {
		return info.GoVersion
	}
	return "unknown"
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type responseEnvelope struct {
	OK      bool       `json:"ok"`
	Service string     `json:"service"`
	Data    any        `json:"data,omitempty"`
	Error   *errorBody `json:"error,omitempty"`
}

func writeData(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(responseEnvelope{OK: true, Service: serviceName, Data: data})
}

func writeServiceError(w http.ResponseWriter, err error) {
	status := statusForError(err)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(responseEnvelope{
		OK:      false,
		Service: serviceName,
		Error:   &errorBody{Code: service.ErrorCode(err), Message: err.Error()},
	})
}

func statusForError(err error) int {
	switch {
	case errors.Is(err, domain.ErrInvalidArgument):
		return http.StatusBadRequest
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, domain.ErrPermission), errors.Is(err, domain.ErrExpired):
		return http.StatusForbidden
	case errors.Is(err, domain.ErrConflict):
		return http.StatusConflict
	case errors.Is(err, domain.ErrSnapshot):
		return http.StatusUnprocessableEntity
	default:
		return http.StatusInternalServerError
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(dst); err != nil {
		writeServiceError(w, serviceValidationError("invalid JSON body: %v", err))
		return false
	}
	return true
}

func serviceValidationError(format string, args ...any) error {
	return fmtErrorf(domain.ErrInvalidArgument, format, args...)
}

func actorFromRequest(r *http.Request, body domain.Actor) domain.Actor {
	if body.ID == "" {
		body.ID = r.Header.Get("X-Actor-ID")
	}
	if body.Role == "" {
		body.Role = r.Header.Get("X-Actor-Role")
	}
	return body
}

func queryActor(r *http.Request) domain.Actor {
	actor := domain.Actor{ID: r.URL.Query().Get("actor_id"), Role: r.URL.Query().Get("actor_role")}
	return actorFromRequest(r, actor)
}

func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}

func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("panic serving %s %s: %v\n%s", r.Method, r.URL.Path, recovered, debug.Stack())
				writeServiceError(w, errors.New("internal server error"))
			}
		}()
		next.ServeHTTP(w, r)
	})
}
