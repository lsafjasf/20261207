package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"memoryd/internal/mock"
	"memoryd/internal/service"
)

type Server struct {
	mux  *http.ServeMux
	svc  *service.Service
	mock *mock.Source
}

func New(svc *service.Service, source *mock.Source) *Server {
	if source == nil {
		source = mock.New()
	}
	s := &Server{mux: http.NewServeMux(), svc: svc, mock: source}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.HandleFunc("GET /api/memories", s.handleListMemories)
	s.mux.HandleFunc("POST /api/memories", s.handleCreateMemory)
	s.mux.HandleFunc("GET /api/memories/{id}", s.handleGetMemory)
	s.mux.HandleFunc("DELETE /api/memories/{id}", s.handleDeleteMemory)
	s.mux.HandleFunc("GET /api/memories/{id}/references", s.handleReferences)
	s.mux.HandleFunc("GET /api/tombstones", s.handleListTombstones)
	s.mux.HandleFunc("GET /api/tombstones/{id}", s.handleGetTombstone)
	s.mux.HandleFunc("GET /api/receipts", s.handleListReceipts)
	s.mux.HandleFunc("GET /api/receipts/{id}", s.handleGetReceipt)
	s.mux.HandleFunc("POST /api/sessions/{id}/replay", s.handleSessionReplay)
	s.mux.HandleFunc("POST /api/imports", s.handleImport)
	s.mux.HandleFunc("GET /api/purges", s.handleListPurges)
	s.mux.HandleFunc("GET /api/purges/{id}", s.handleGetPurge)
	s.mux.HandleFunc("POST /api/purges/{id}/retry", s.handleRetryPurge)
	s.mux.HandleFunc("GET /api/tasks", s.handleListTasks)
	s.mux.HandleFunc("GET /api/tasks/{id}", s.handleGetTask)
	s.mux.HandleFunc("POST /api/tasks/{id}/confirm", s.handleConfirmTask)
	s.mux.HandleFunc("POST /api/backups", s.handleCreateBackup)
	s.mux.HandleFunc("GET /api/backups", s.handleListBackups)
	s.mux.HandleFunc("GET /api/backups/{id}", s.handleGetBackup)
	s.mux.HandleFunc("POST /api/restores/preview", s.handlePreviewRestore)
	s.mux.HandleFunc("POST /api/restores", s.handleExecuteRestore)
	s.mux.HandleFunc("GET /api/restores", s.handleListRestores)
	s.mux.HandleFunc("GET /api/restores/{id}", s.handleGetRestore)
	s.mux.HandleFunc("GET /api/restore-plans/{id}", s.handleGetPlan)
	s.mux.HandleFunc("GET /api/history", s.handleListHistory)
	s.mux.HandleFunc("GET /api/history/{id}", s.handleGetHistory)
	s.mux.HandleFunc("GET /api/mock/summaries", s.handleListMockSummaries)
	s.mux.HandleFunc("GET /api/mock/summaries/{id}", s.handleMockSummary)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "memoryd"})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(value)
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	kind := "internal"
	var svcErr *service.Error
	if errors.As(err, &svcErr) {
		kind = svcErr.Kind
		switch kind {
		case "validation":
			status = http.StatusBadRequest
		case "not_found":
			status = http.StatusNotFound
		case "conflict":
			status = http.StatusConflict
		}
	}
	writeJSON(w, status, map[string]any{
		"error": map[string]string{"kind": kind, "message": err.Error()},
	})
}

func decodeJSON(r *http.Request, target any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(r.Body, 8<<20))
	if err := decoder.Decode(target); err != nil {
		return err
	}
	return nil
}
