// Package httpapi exposes the interest consent service over HTTP using
// only the Go standard library (Go 1.24 method-aware ServeMux patterns).
package httpapi

import (
	"errors"
	"net/http"

	"interest-consent/internal/interest"
)

type Server struct {
	svc *interest.Service
}

func New(svc *interest.Service) *Server { return &Server{svc: svc} }

// Routes registers every endpoint. User identity comes from the
// X-User-Id header: there is no ambient identity in this service.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/users/{userId}/infer", s.handleInfer)
	mux.HandleFunc("GET /api/users/{userId}/items", s.handleListItems)
	mux.HandleFunc("POST /api/items/{itemId}/authorize", s.handleAuthorize)
	mux.HandleFunc("POST /api/items/{itemId}/enable", s.handleEnable)
	mux.HandleFunc("POST /api/items/{itemId}/disable", s.handleDisable)
	mux.HandleFunc("POST /api/items/{itemId}/revoke", s.handleRevoke)
	mux.HandleFunc("GET /api/users/{userId}/context", s.handleContext)
	mux.HandleFunc("GET /api/users/{userId}/usage", s.handleUsage)
	mux.HandleFunc("GET /api/users/{userId}/snapshots", s.handleSnapshots)
	mux.HandleFunc("GET /api/items/{itemId}/history", s.handleItemHistory)
	mux.HandleFunc("POST /api/items/{itemId}/leases", s.handleAcquireLease)
	mux.HandleFunc("POST /api/leases/{leaseId}/release", s.handleReleaseLease)
	mux.HandleFunc("GET /api/users/{userId}/leases", s.handleListLeases)
	mux.HandleFunc("GET /api/reconcile", s.handleReconcile)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	return mux
}

func statusFor(err error) int {
	switch {
	case errors.Is(err, interest.ErrItemNotFound), errors.Is(err, interest.ErrLeaseNotFound):
		return http.StatusNotFound
	case errors.Is(err, interest.ErrWrongUser):
		return http.StatusForbidden
	case errors.Is(err, interest.ErrPhaseConflict):
		return http.StatusConflict
	default:
		return http.StatusBadRequest
	}
}
