package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"runtime"
	"strings"

	"memorytrace/internal/domain"
	"memorytrace/internal/service"
)

type Server struct {
	svc *service.Service
}

func New(svc *service.Service) *Server {
	return &Server{svc: svc}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)

	mux.HandleFunc("GET /v1/sources", s.listSources)
	mux.HandleFunc("GET /v1/sources/{id}", s.getSource)
	mux.HandleFunc("POST /v1/sources/{id}/delete", s.deleteSource)

	mux.HandleFunc("GET /v1/memories", s.listMemories)
	mux.HandleFunc("POST /v1/memories", s.addMemory)
	mux.HandleFunc("GET /v1/memories/{id}", s.getMemory)
	mux.HandleFunc("POST /v1/memories/{id}/revoke", s.revokeMemory)

	mux.HandleFunc("GET /v1/leases", s.listLeases)
	mux.HandleFunc("POST /v1/recall", s.recall)

	mux.HandleFunc("POST /v1/answers", s.generateAnswer)
	mux.HandleFunc("GET /v1/answers", s.listAnswers)
	mux.HandleFunc("GET /v1/answers/{id}", s.getAnswer)
	mux.HandleFunc("POST /v1/answers/{id}/review/start", s.startReview)
	mux.HandleFunc("GET /v1/answers/{id}/review", s.reviewProgress)
	mux.HandleFunc("POST /v1/answers/{id}/sentences/{sid}/review", s.reviewSentence)
	mux.HandleFunc("POST /v1/answers/{id}/sentences/{sid}/select-memory", s.selectMemory)
	mux.HandleFunc("GET /v1/answers/{id}/sentences/{sid}/trace", s.traceSentence)
	mux.HandleFunc("GET /v1/sentences/{sid}/trace", s.traceSentenceByID)
	mux.HandleFunc("POST /v1/answers/{id}/archive", s.archiveAnswer)
	mux.HandleFunc("POST /v1/answers/{id}/delete", s.deleteAnswer)
	mux.HandleFunc("DELETE /v1/answers/{id}", s.deleteAnswer)

	mux.HandleFunc("GET /v1/archives", s.listArchives)
	mux.HandleFunc("GET /v1/regenerations", s.listRegenerations)
	mux.HandleFunc("GET /v1/reviews", s.listReviews)
	mux.HandleFunc("GET /v1/audit", s.listAudit)
	return mux
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":          "ok",
		"service_version": domain.ServiceVersion,
		"schema_version":  domain.SchemaVersion,
		"go_version":      runtime.Version(),
		"state_file":      s.svc.StatePath(),
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, service.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, service.ErrConflict), errors.Is(err, service.ErrNoValidMemory):
		status = http.StatusConflict
	case errors.Is(err, service.ErrInvalidRequest):
		status = http.StatusBadRequest
	}
	writeJSON(w, status, map[string]any{"error": err.Error()})
}

func decodeJSON(r *http.Request, target any, optional bool) error {
	if r.Body == nil {
		if optional {
			return nil
		}
		return service.ErrInvalidRequest
	}
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(target)
	if errors.Is(err, io.EOF) && optional {
		return nil
	}
	if err != nil {
		return errors.Join(service.ErrInvalidRequest, err)
	}
	return nil
}

func queryBool(r *http.Request, name string) bool {
	value := strings.ToLower(strings.TrimSpace(r.URL.Query().Get(name)))
	return value == "1" || value == "true" || value == "yes"
}
