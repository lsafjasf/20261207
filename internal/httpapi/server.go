// Package httpapi exposes the change-note operation service over the Go 1.24
// standard-library net/http ServeMux with JSON handlers.
package httpapi

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"changenotes/internal/domain"
	"changenotes/internal/service"
)

type Server struct {
	svc *service.Service
	mux *http.ServeMux
}

func New(svc *service.Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler { return s.logging(s.mux) }

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealth)

	s.mux.HandleFunc("GET /v1/releases", s.handleListReleases)
	s.mux.HandleFunc("GET /v1/releases/{version}", s.handleGetRelease)
	s.mux.HandleFunc("POST /v1/releases/{version}/recover", s.handleRecover)
	s.mux.HandleFunc("POST /v1/releases/{version}/review/start", s.handleStartReview)
	s.mux.HandleFunc("POST /v1/releases/{version}/paragraphs/{id}/review", s.handleReview)
	s.mux.HandleFunc("POST /v1/releases/{version}/order", s.handleReorder)
	s.mux.HandleFunc("POST /v1/releases/{version}/deliver", s.handleDeliver)
	s.mux.HandleFunc("GET /v1/releases/{version}/delivery", s.handleGetDelivery)
	s.mux.HandleFunc("POST /v1/releases/{version}/summaries", s.handleAddSummary)

	s.mux.HandleFunc("POST /v1/withdrawals", s.handleWithdraw)
	s.mux.HandleFunc("GET /v1/withdrawals", s.handleListWithdrawals)

	s.mux.HandleFunc("POST /v1/rollbacks/{id}/revoke", s.handleRevokeRollback)
	s.mux.HandleFunc("GET /v1/rollbacks", s.handleListRollbacks)
	s.mux.HandleFunc("GET /v1/rollbacks/{id}", s.handleGetRollback)

	s.mux.HandleFunc("GET /v1/incidents", s.handleListIncidents)
	s.mux.HandleFunc("GET /v1/incidents/{id}", s.handleGetIncident)
	s.mux.HandleFunc("GET /v1/commits", s.handleListCommits)
	s.mux.HandleFunc("GET /v1/snapshots", s.handleListSnapshots)
	s.mux.HandleFunc("GET /v1/conflicts/summary", s.handleConflictSummary)
	s.mux.HandleFunc("GET /v1/audit", s.handleAudit)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "service": "change-notes", "at": time.Now().UTC().Format(time.RFC3339)})
}

func (s *Server) handleListReleases(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"releases": s.svc.ListReleases()})
}

func (s *Server) handleGetRelease(w http.ResponseWriter, r *http.Request) {
	view, err := s.svc.GetRelease(r.PathValue("version"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleRecover(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Actor string `json:"actor"`
	}
	decodeBody(r, &body)
	res, err := s.svc.Recover(r.PathValue("version"), body.Actor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleStartReview(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Actor string `json:"actor"`
	}
	decodeBody(r, &body)
	view, err := s.svc.StartReview(r.PathValue("version"), body.Actor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleReview(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Decision string `json:"decision"`
		Actor    string `json:"actor"`
		Comment  string `json:"comment"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, err)
		return
	}
	p, err := s.svc.ReviewParagraph(r.PathValue("version"), r.PathValue("id"), body.Decision, body.Actor, body.Comment)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleReorder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Order []string `json:"order"`
		Actor string   `json:"actor"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, err)
		return
	}
	view, err := s.svc.Reorder(r.PathValue("version"), body.Order, body.Actor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleDeliver(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Actor string `json:"actor"`
	}
	decodeBody(r, &body)
	d, err := s.svc.Deliver(r.PathValue("version"), body.Actor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) handleGetDelivery(w http.ResponseWriter, r *http.Request) {
	rev := 0
	if q := r.URL.Query().Get("revision"); q != "" {
		parsed, err := strconv.Atoi(q)
		if err != nil {
			writeError(w, domain.Invalid("revision 必须是整数"))
			return
		}
		rev = parsed
	}
	d, err := s.svc.GetDelivery(r.PathValue("version"), rev)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) handleAddSummary(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Author     string             `json:"author"`
		Text       string             `json:"text"`
		DedupKey   string             `json:"dedup_key"`
		Section    string             `json:"section"`
		SourceRefs []domain.SourceRef `json:"source_refs"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, err)
		return
	}
	m, err := s.svc.AddSummary(r.PathValue("version"), body.Author, body.Text, body.DedupKey, body.Section, body.SourceRefs)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, m)
}

func decodeBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return domain.Invalid("请求体解析失败: " + err.Error())
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	var ae *domain.APIError
	if !errors.As(err, &ae) {
		log.Printf("unexpected error: %v", err)
		ae = domain.NewError("internal_error", err.Error())
	}
	status := http.StatusInternalServerError
	switch ae.Code {
	case "not_found":
		status = http.StatusNotFound
	case "conflict":
		status = http.StatusConflict
	case "invalid_request":
		status = http.StatusBadRequest
	}
	writeJSON(w, status, map[string]any{"error": ae})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (s *Server) logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(rec, r)
		log.Printf("%s %s -> %d (%s)", r.Method, r.URL.RequestURI(), rec.status, time.Since(start).Round(time.Millisecond))
	})
}
