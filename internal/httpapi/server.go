// Package httpapi 暴露语音转任务的 HTTP 接口：提交语音、查看分步提交、
// 逐项确认、定稿投递，以及联系人目录管理。
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"

	"voicetask/internal/pipeline"
)

type Server struct {
	pipe *pipeline.Pipeline
}

func New(pipe *pipeline.Pipeline) *Server {
	return &Server{pipe: pipe}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("POST /v1/voice-messages", s.ingest)
	mux.HandleFunc("GET /v1/submissions/{id}", s.getSubmission)
	mux.HandleFunc("POST /v1/submissions/{id}/items/{itemID}/decision", s.decide)
	mux.HandleFunc("POST /v1/submissions/{id}/finalize", s.finalize)
	mux.HandleFunc("GET /v1/contacts", s.listContacts)
	mux.HandleFunc("POST /v1/contacts", s.addContact)
	return withJSON(mux)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func withJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decode(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func statusFor(err error) int {
	if errors.Is(err, os.ErrNotExist) {
		return http.StatusNotFound
	}
	if errors.Is(err, pipeline.ErrFinalized) {
		return http.StatusConflict
	}
	return http.StatusUnprocessableEntity
}
