package review

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

type DemoRunner func(context.Context) (any, error)

type HTTPServer struct {
	service    *Service
	mux        *http.ServeMux
	demoRunner DemoRunner
}

func NewHTTPServer(service *Service) *HTTPServer {
	server := &HTTPServer{service: service, mux: http.NewServeMux()}
	server.routes()
	return server
}

func (h *HTTPServer) SetDemoRunner(runner DemoRunner) {
	h.demoRunner = runner
}

func (h *HTTPServer) Handler() http.Handler {
	return h.mux
}

func (h *HTTPServer) ListenAndServe(addr string) error {
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           h.mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("reviewdedupe HTTP listening on %s", addr)
	return httpServer.ListenAndServe()
}

func (h *HTTPServer) routes() {
	h.mux.HandleFunc("GET /healthz", h.handleHealth)
	h.mux.HandleFunc("GET /{$}", h.handleIndex)
	h.mux.HandleFunc("GET /index.html", h.handleIndex)

	h.mux.HandleFunc("POST /api/submissions", h.handleSubmit)
	h.mux.HandleFunc("GET /api/snapshot", h.handleSnapshot)
	h.mux.HandleFunc("GET /api/comments", h.handleListComments)
	h.mux.HandleFunc("GET /api/comments/{id}", h.handleGetComment)
	h.mux.HandleFunc("POST /api/comments/{id}/actions", h.handleCommentAction)
	h.mux.HandleFunc("GET /api/executions", h.handleExecutions)
	h.mux.HandleFunc("GET /api/revisions", h.handleRevisions)

	h.mux.HandleFunc("GET /api/leases", h.handleListLeases)
	h.mux.HandleFunc("POST /api/leases", h.handleAcquireLease)
	h.mux.HandleFunc("POST /api/leases/{id}/renew", h.handleRenewLease)
	h.mux.HandleFunc("POST /api/leases/{id}/release", h.handleReleaseLease)

	h.mux.HandleFunc("POST /api/demo/run", h.handleDemoRun)
}

func (h *HTTPServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"schema_version": SchemaVersion,
		"time":           time.Now().UTC(),
	})
}

func (h *HTTPServer) handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(indexHTML)
}

func (h *HTTPServer) handleSubmit(w http.ResponseWriter, r *http.Request) {
	var submission Submission
	if err := decodeJSON(r, &submission); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	report, err := h.service.ApplySubmission(submission)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *HTTPServer) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.service.Snapshot())
}

func (h *HTTPServer) handleListComments(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	filter := CommentFilter{
		Repo:      strings.TrimSpace(query.Get("repo")),
		Status:    strings.TrimSpace(query.Get("status")),
		IssueType: strings.TrimSpace(query.Get("issue_type")),
		Assignee:  strings.TrimSpace(query.Get("assignee")),
		Stale:     query.Get("stale") == "1" || query.Get("stale") == "true",
	}
	writeJSON(w, http.StatusOK, map[string]any{"comments": h.service.ListComments(filter)})
}

func (h *HTTPServer) handleGetComment(w http.ResponseWriter, r *http.Request) {
	comment, err := h.service.GetComment(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, comment)
}

func (h *HTTPServer) handleCommentAction(w http.ResponseWriter, r *http.Request) {
	var action Action
	if err := decodeJSON(r, &action); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	action.CommentID = r.PathValue("id")
	comment, duplicate, err := h.service.ApplyAction(action)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"comment": comment, "duplicate": duplicate})
}

func (h *HTTPServer) handleExecutions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"executions": h.service.ListExecutions()})
}

func (h *HTTPServer) handleRevisions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"revisions": h.service.ListRevisions()})
}

func (h *HTTPServer) handleListLeases(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"leases": h.service.ListLeases()})
}

func (h *HTTPServer) handleAcquireLease(w http.ResponseWriter, r *http.Request) {
	var request LeaseRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	lease, err := h.service.AcquireLease(request)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, lease)
}

func (h *HTTPServer) handleRenewLease(w http.ResponseWriter, r *http.Request) {
	var request struct {
		TTLSeconds int `json:"ttl_seconds"`
	}
	_ = decodeJSON(r, &request)
	lease, err := h.service.RenewLease(r.PathValue("id"), request.TTLSeconds)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, lease)
}

func (h *HTTPServer) handleReleaseLease(w http.ResponseWriter, r *http.Request) {
	lease, err := h.service.ReleaseLease(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, lease)
}

func (h *HTTPServer) handleDemoRun(w http.ResponseWriter, r *http.Request) {
	if h.demoRunner == nil {
		writeError(w, http.StatusNotFound, "demo runner is not configured")
		return
	}
	result, err := h.demoRunner(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func decodeJSON(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 16<<20))
	if err := decoder.Decode(target); err != nil {
		return errors.New("invalid JSON request body: " + err.Error())
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": message})
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrInvalid):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrLease):
		writeError(w, http.StatusConflict, err.Error())
	default:
		log.Printf("request failed: %v", err)
		writeError(w, http.StatusInternalServerError, "internal review service error")
	}
}
