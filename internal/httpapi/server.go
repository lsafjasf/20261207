package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"notescribe/internal/auth"
	"notescribe/internal/service"
)

// Server 持有应用服务并注册标准库路由。
type Server struct {
	svc *service.Service
	mux *http.ServeMux
}

func New(svc *service.Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes() {
	m := s.mux
	m.HandleFunc("GET /api/v1/me", s.me)
	m.HandleFunc("GET /api/v1/pages", s.listPages)
	m.HandleFunc("POST /api/v1/mock/seed", s.seed)
	m.HandleFunc("POST /api/v1/pages/{id}/recognize", s.rerun)
	m.HandleFunc("GET /api/v1/pages/{id}", s.getPage)
	m.HandleFunc("GET /api/v1/pages/{id}/pending", s.pending)
	m.HandleFunc("POST /api/v1/pages/{id}/advance", s.advance)
	m.HandleFunc("POST /api/v1/pages/{id}/manual-words", s.addManual)
	m.HandleFunc("POST /api/v1/words/{id}/confirm", s.confirm)
	m.HandleFunc("POST /api/v1/words/{id}/annotate", s.annotate)
	m.HandleFunc("GET /api/v1/failures", s.failures)
	m.HandleFunc("POST /api/v1/failures/{id}/handle", s.handleFailure)
	m.HandleFunc("GET /api/v1/audit", s.audit)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	u, ok := requireUser(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func requireUser(w http.ResponseWriter, r *http.Request) (auth.User, bool) {
	u, err := auth.FromRequest(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "missing or unknown X-User-Id")
		return auth.User{}, false
	}
	return u, true
}

func writeJSON(w http.ResponseWriter, status int, body interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeBody(r *http.Request, dst interface{}) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func mapServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrForbidden):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, service.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrAlreadyConfirmed):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, service.ErrInvalidCandidate), errors.Is(err, service.ErrInvalidStage):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}
