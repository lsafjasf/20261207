package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"redaction-gateway/internal/domain"
	"redaction-gateway/internal/service"
)

type Server struct {
	svc *service.Service
	mux *http.ServeMux
}

func New(svc *service.Service) *Server {
	server := &Server{svc: svc, mux: http.NewServeMux()}
	server.routes()
	return server
}

func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) ListenAndServe(address string) error {
	httpServer := &http.Server{
		Addr:              address,
		Handler:           s.mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	return httpServer.ListenAndServe()
}

func (s *Server) routes() {
	s.mux.HandleFunc("/", s.notFound)
	s.mux.HandleFunc("GET /healthz", s.health)
	s.mux.HandleFunc("POST /v1/cases", s.createCase)
	s.mux.HandleFunc("GET /v1/cases", s.listCases)
	s.mux.HandleFunc("GET /v1/cases/{id}", s.getCase)
	s.mux.HandleFunc("POST /v1/cases/{id}/detect", s.detect)
	s.mux.HandleFunc("POST /v1/cases/{id}/regions", s.addRegion)
	s.mux.HandleFunc("PATCH /v1/cases/{id}/regions/{regionID}", s.reviewRegion)
	s.mux.HandleFunc("POST /v1/cases/{id}/review/confirm", s.confirmReview)
	s.mux.HandleFunc("POST /v1/cases/{id}/redact", s.redact)
	s.mux.HandleFunc("POST /v1/cases/{id}/model-calls", s.invokeModel)
	s.mux.HandleFunc("POST /v1/cases/{id}/original-access", s.requestOriginalAccess)
	s.mux.HandleFunc("GET /v1/cases/{id}/original", s.downloadOriginal)
	s.mux.HandleFunc("GET /v1/receipts", s.listReceipts)
	s.mux.HandleFunc("GET /v1/policies", s.listPolicies)
	s.mux.HandleFunc("GET /v1/policies/events", s.listPolicyEvents)
	s.mux.HandleFunc("POST /v1/policies/rollback", s.rollbackPolicy)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "image-redaction-gateway"})
}

func (s *Server) notFound(w http.ResponseWriter, request *http.Request) {
	writeJSON(w, http.StatusNotFound, map[string]any{
		"error": map[string]string{
			"code":    "route_not_found",
			"message": "route not found",
			"path":    request.URL.Path,
		},
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, request *http.Request, err error) {
	writeJSON(w, statusForError(err), map[string]any{
		"error": map[string]string{
			"message": err.Error(),
			"path":    request.URL.Path,
		},
	})
}

func statusForError(err error) int {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, domain.ErrPermissionDenied):
		return http.StatusForbidden
	case errors.Is(err, domain.ErrInvalidRequest), errors.Is(err, domain.ErrInvalidRect):
		return http.StatusBadRequest
	case errors.Is(err, domain.ErrWorkflow):
		return http.StatusConflict
	case errors.Is(err, domain.ErrRedactionBlocked):
		return http.StatusUnprocessableEntity
	case errors.Is(err, domain.ErrPolicyRollback), errors.Is(err, domain.ErrReceiptDelivery):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

func actorFromRequest(request *http.Request, provided domain.Actor) domain.Actor {
	if provided.ID == "" {
		provided.ID = request.Header.Get("X-Actor-ID")
	}
	if provided.Role == "" {
		provided.Role = domain.Role(request.Header.Get("X-Actor-Role"))
	}
	return provided
}
