package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"code-routing/internal/routing"
	"code-routing/internal/store"
)

// Server wires the routing service to a standard-library ServeMux.
type Server struct {
	svc     *routing.Service
	store   *store.Store
	logger  *slog.Logger
	handler http.Handler
}

func New(svc *routing.Service, st *store.Store, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	s := &Server{svc: svc, store: st, logger: logger}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /api/v1/overview", s.overview)

	mux.HandleFunc("POST /api/v1/queries", s.createQuery)
	mux.HandleFunc("GET /api/v1/queries", s.listQueries)
	mux.HandleFunc("GET /api/v1/queries/{id}", s.getQuery)

	mux.HandleFunc("GET /api/v1/questions", s.listQuestions)
	mux.HandleFunc("GET /api/v1/repositories", s.listRepositories)
	mux.HandleFunc("GET /api/v1/fragments", s.listFragments)
	mux.HandleFunc("GET /api/v1/references", s.listReferences)
	mux.HandleFunc("GET /api/v1/gaps", s.listGaps)
	mux.HandleFunc("POST /api/v1/gaps/{id}/resolve", s.resolveGap)
	mux.HandleFunc("GET /api/v1/leases", s.listLeases)
	mux.HandleFunc("POST /api/v1/leases", s.acquireLease)
	mux.HandleFunc("POST /api/v1/leases/{id}/release", s.releaseLease)
	mux.HandleFunc("POST /api/v1/leases/sweep", s.sweepLeases)

	mux.HandleFunc("POST /api/v1/repositories/{id}/revoke", s.revokeRepo)
	mux.HandleFunc("POST /api/v1/repositories/{id}/grant", s.grantRepo)
	mux.HandleFunc("GET /api/v1/permissions", s.permissionEvents)
	mux.HandleFunc("GET /api/v1/reconcile", s.reconcile)

	s.handler = mux
	return s
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler { return s.handler }

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) overview(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"repositories": s.svc.Repositories(),
		"fragments":    s.svc.Fragments(),
		"references":   s.svc.References(),
		"questions":    s.svc.Questions(),
		"open_gaps":    countOpenGaps(s.svc.Gaps()),
		"json_files":   s.store.Paths(),
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write response", "error", err)
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"error": code, "message": message})
}

// mapError turns service errors into stable HTTP status codes.
func mapError(w http.ResponseWriter, err error) {
	if routing.IsNotFound(err) {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	} else {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
	}
}
