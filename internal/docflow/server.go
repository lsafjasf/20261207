package docflow

import (
	"encoding/json"
	"net/http"
	"strings"
)

type Server struct {
	svc *Service
	mux *http.ServeMux
}

func NewServer(svc *Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /health", s.health)
	s.mux.HandleFunc("GET /v1/documents", s.list)
	s.mux.HandleFunc("POST /v1/documents", s.create)
	s.mux.HandleFunc("GET /v1/documents/{id}", s.get)
	s.mux.HandleFunc("POST /v1/documents/{id}/advance", s.advance)
	s.mux.HandleFunc("POST /v1/documents/{id}/extract", s.extract)
	s.mux.HandleFunc("POST /v1/documents/{id}/merge", s.merge)
	s.mux.HandleFunc("POST /v1/documents/{id}/reparse", s.reparse)
	s.mux.HandleFunc("POST /v1/documents/{id}/confirm", s.confirm)
	s.mux.HandleFunc("POST /v1/documents/{id}/columns/reorder", s.reorder)
	s.mux.HandleFunc("POST /v1/documents/{id}/tables/link", s.linkTable)
	s.mux.HandleFunc("POST /v1/documents/{id}/lock", s.lock)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func bearer(r *http.Request) string {
	value := r.Header.Get("Authorization")
	return strings.TrimPrefix(value, "Bearer ")
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	docs, err := s.svc.List(bearer(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, docs)
}

type createRequest struct {
	Source string `json:"source"`
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	doc, err := s.svc.Create(bearer(r), req.Source)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, doc)
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	doc, err := s.svc.Get(bearer(r), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (s *Server) advance(w http.ResponseWriter, r *http.Request) {
	doc, err := s.svc.Advance(bearer(r), r.PathValue("id"), r.Header.Get("X-Source"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

type extractRequest struct {
	Kind BlockType `json:"kind"`
}

func (s *Server) extract(w http.ResponseWriter, r *http.Request) {
	var req extractRequest
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	doc, err := s.svc.Extract(bearer(r), r.PathValue("id"), r.Header.Get("X-Source"), req.Kind)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (s *Server) merge(w http.ResponseWriter, r *http.Request) {
	doc, err := s.svc.Merge(bearer(r), r.PathValue("id"), r.Header.Get("X-Source"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (s *Server) reparse(w http.ResponseWriter, r *http.Request) {
	doc, err := s.svc.Reparse(bearer(r), r.PathValue("id"), r.Header.Get("X-Source"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

type confirmRequest struct {
	BlockID string `json:"blockId"`
}

func (s *Server) confirm(w http.ResponseWriter, r *http.Request) {
	var req confirmRequest
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	doc, err := s.svc.Confirm(bearer(r), r.PathValue("id"), r.Header.Get("X-Source"), req.BlockID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

type reorderRequest struct {
	Page    int      `json:"page"`
	Columns []string `json:"columns"`
}

func (s *Server) reorder(w http.ResponseWriter, r *http.Request) {
	var req reorderRequest
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	doc, err := s.svc.ReorderColumns(bearer(r), r.PathValue("id"), r.Header.Get("X-Source"), req.Page, req.Columns)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

type linkRequest struct {
	FirstBlockID  string `json:"firstBlockId"`
	SecondBlockID string `json:"secondBlockId"`
}

func (s *Server) linkTable(w http.ResponseWriter, r *http.Request) {
	var req linkRequest
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	doc, err := s.svc.LinkTable(bearer(r), r.PathValue("id"), r.Header.Get("X-Source"),
		req.FirstBlockID, req.SecondBlockID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (s *Server) lock(w http.ResponseWriter, r *http.Request) {
	doc, err := s.svc.Lock(bearer(r), r.PathValue("id"), r.Header.Get("X-Source"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func decode(r *http.Request, target any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		return errValidation("请求体 JSON 无效: " + err.Error())
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, err error) {
	if apiErr, ok := err.(*APIError); ok {
		writeJSON(w, apiErr.Status, apiErr)
		return
	}
	writeJSON(w, http.StatusInternalServerError,
		&APIError{Status: http.StatusInternalServerError, Code: "internal", Message: err.Error()})
}
