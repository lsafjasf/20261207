// Package httpapi 用标准库 net/http 暴露锚点系统的控制入口。
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"speakerdesk/internal/anchor"
	"speakerdesk/internal/lease"
	"speakerdesk/internal/service"
)

// Server 持有服务依赖与路由。
type Server struct {
	svc *service.Service
	mux *http.ServeMux
}

// New 构建路由完整的 HTTP 服务。
func New(svc *service.Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// mapError 把领域错误映射为合适的 HTTP 状态码。
func mapError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, anchor.ErrNotFound):
		writeError(w, http.StatusNotFound, err)
	case errors.Is(err, anchor.ErrSpeakerUnknown):
		writeError(w, http.StatusBadRequest, err)
	case errors.Is(err, lease.ErrResourceHeld), errors.Is(err, lease.ErrNotActive):
		writeError(w, http.StatusConflict, err)
	case errors.Is(err, service.ErrLeaseRequired):
		writeError(w, http.StatusConflict, err)
	default:
		writeError(w, http.StatusBadRequest, err)
	}
}
