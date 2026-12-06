package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"uid4-0060/internal/release"
)

type Server struct {
	service *release.Service
	mux     *http.ServeMux
}

func New(service *release.Service) *Server {
	server := &Server{
		service: service,
		mux:     http.NewServeMux(),
	}
	server.routes()
	return server
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /", s.handleIndex)
	s.mux.HandleFunc("GET /healthz", s.handleHealth)

	s.mux.HandleFunc("GET /api/tenants", s.handleListTenants)
	s.mux.HandleFunc("GET /api/tenants/{tenantID}", s.handleGetTenant)
	s.mux.HandleFunc("PATCH /api/tenants/{tenantID}", s.handleUpdateTenant)
	s.mux.HandleFunc("PUT /api/tenants/{tenantID}", s.handleUpdateTenant)
	s.mux.HandleFunc("GET /api/tenants/{tenantID}/retractions", s.handleListRetractions)
	s.mux.HandleFunc("POST /api/tenants/{tenantID}/retractions", s.handleCreateRetraction)

	s.mux.HandleFunc("POST /api/reviews", s.handleCreateReview)
	s.mux.HandleFunc("GET /api/reviews/{reviewID}", s.handleGetReview)
	s.mux.HandleFunc("GET /api/reviews/{reviewID}/items/{entryID}", s.handleGetReviewItem)
	s.mux.HandleFunc("POST /api/reviews/{reviewID}/send", s.handleSendReview)

	s.mux.HandleFunc("GET /api/snapshots/{snapshotID}", s.handleGetSnapshot)
	s.mux.HandleFunc("PUT /api/snapshots/{snapshotID}", s.handleImmutableSnapshot)
	s.mux.HandleFunc("PATCH /api/snapshots/{snapshotID}", s.handleImmutableSnapshot)
	s.mux.HandleFunc("DELETE /api/snapshots/{snapshotID}", s.handleImmutableSnapshot)

	s.mux.HandleFunc("GET /api/diagnostics/scopes", s.handleScopeDiagnostics)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service": "tenant-scoped release notes",
		"version": "1",
		"endpoints": []string{
			"GET /healthz",
			"GET /api/tenants",
			"POST /api/reviews",
			"GET /api/reviews/{reviewID}",
			"GET /api/reviews/{reviewID}/items/{entryID}",
			"POST /api/reviews/{reviewID}/send",
			"GET /api/snapshots/{snapshotID}",
			"POST /api/tenants/{tenantID}/retractions",
			"GET /api/tenants/{tenantID}/retractions",
		},
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleListTenants(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"tenants": s.service.ListTenants()})
}

func (s *Server) handleGetTenant(w http.ResponseWriter, r *http.Request) {
	tenant, err := s.service.GetTenant(r.PathValue("tenantID"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tenant)
}

func (s *Server) handleUpdateTenant(w http.ResponseWriter, r *http.Request) {
	var patch release.TenantPatch
	if err := decodeJSON(w, r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	tenant, err := s.service.UpdateTenant(r.PathValue("tenantID"), patch)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tenant)
}

type reviewRequest struct {
	TenantID    string    `json:"tenant_id"`
	Version     string    `json:"version,omitempty"`
	Permissions *[]string `json:"permissions,omitempty"`
}

func (s *Server) handleCreateReview(w http.ResponseWriter, r *http.Request) {
	var request reviewRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	review, err := s.service.BuildReview(release.ReviewRequest{
		TenantID:    request.TenantID,
		Version:     request.Version,
		Permissions: request.Permissions,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, review)
}

func (s *Server) handleGetReview(w http.ResponseWriter, r *http.Request) {
	review, err := s.service.GetReview(r.PathValue("reviewID"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, review)
}

func (s *Server) handleGetReviewItem(w http.ResponseWriter, r *http.Request) {
	item, err := s.service.GetReviewItem(r.PathValue("reviewID"), r.PathValue("entryID"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleSendReview(w http.ResponseWriter, r *http.Request) {
	snapshot, err := s.service.SendReview(r.PathValue("reviewID"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, snapshot)
}

func (s *Server) handleGetSnapshot(w http.ResponseWriter, r *http.Request) {
	snapshot, err := s.service.GetSnapshot(r.PathValue("snapshotID"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

func (s *Server) handleImmutableSnapshot(w http.ResponseWriter, r *http.Request) {
	_, err := s.service.GetSnapshot(r.PathValue("snapshotID"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeError(w, http.StatusConflict, "immutable_sent_note", "sent release notes cannot be modified or deleted")
}

type retractionRequest struct {
	SnapshotID string   `json:"snapshot_id"`
	EntryIDs   []string `json:"entry_ids,omitempty"`
	Reason     string   `json:"reason,omitempty"`
}

func (s *Server) handleCreateRetraction(w http.ResponseWriter, r *http.Request) {
	var request retractionRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	record, err := s.service.Retract(release.RetractionRequest{
		TenantID:   r.PathValue("tenantID"),
		SnapshotID: request.SnapshotID,
		EntryIDs:   request.EntryIDs,
		Reason:     request.Reason,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, record)
}

func (s *Server) handleListRetractions(w http.ResponseWriter, r *http.Request) {
	records, err := s.service.ListRetractions(r.PathValue("tenantID"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"retractions": records})
}

func (s *Server) handleScopeDiagnostics(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"scopes": s.service.CacheInfo()})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode request body: %w", err)
	}
	var extra any
	err := decoder.Decode(&extra)
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err == nil {
		return errors.New("request body must contain one JSON object")
	}
	return fmt.Errorf("decode trailing request data: %w", err)
}

func writeServiceError(w http.ResponseWriter, err error) {
	var serviceErr *release.ServiceError
	if !errors.As(err, &serviceErr) {
		writeError(w, http.StatusInternalServerError, "internal", "internal server error")
		return
	}
	status := http.StatusInternalServerError
	switch serviceErr.Code {
	case "not_found":
		status = http.StatusNotFound
	case "forbidden", "future_version":
		status = http.StatusForbidden
	case "invalid_request", "invalid_version", "invalid_json":
		status = http.StatusBadRequest
	case "already_sent", "conflict", "immutable_sent_note":
		status = http.StatusConflict
	case "persistence_failed":
		status = http.StatusInternalServerError
	}
	writeError(w, status, serviceErr.Code, serviceErr.Message)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{
			"code":    code,
			"message": message,
		},
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
