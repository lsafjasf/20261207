package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"ownershipsvc/internal/ownership"
)

type Server struct {
	svc *ownership.Service
	mux *http.ServeMux
}

func New(svc *ownership.Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	s.mux.HandleFunc("GET /v1/candidates", s.candidates)
	s.mux.HandleFunc("GET /v1/owners", s.owner)
	s.mux.HandleFunc("GET /v1/overrides", s.listOverrides)
	s.mux.HandleFunc("POST /v1/overrides", s.addOverride)
	s.mux.HandleFunc("POST /v1/overrides/recompute", s.recompute)
	s.mux.HandleFunc("POST /v1/overrides/review", s.review)
	s.mux.HandleFunc("GET /v1/snapshots", s.snapshots)
	s.mux.HandleFunc("GET /v1/snapshots/{id}", s.snapshot)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) candidates(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	if path == "" {
		writeError(w, http.StatusBadRequest, "query param path is required")
		return
	}
	cs, err := s.svc.Candidates(path)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": path, "candidates": cs})
}

func (s *Server) owner(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	if path == "" {
		writeError(w, http.StatusBadRequest, "query param path is required")
		return
	}
	resp, err := s.svc.EffectiveOwner(path)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

type overrideReq struct {
	Path     string `json:"path"`
	User     string `json:"user"`
	Reviewer string `json:"reviewer"`
	Reason   string `json:"reason"`
	TTLHours int    `json:"ttlHours"`
}

func (s *Server) addOverride(w http.ResponseWriter, r *http.Request) {
	var req overrideReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	if req.TTLHours <= 0 {
		req.TTLHours = 24 * 30
	}
	ov, err := s.svc.AddOverride(req.Path, req.User, req.Reviewer, req.Reason, time.Duration(req.TTLHours)*time.Hour)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, ov)
}

type pathReq struct {
	Path string `json:"path"`
}

func (s *Server) recompute(w http.ResponseWriter, r *http.Request) {
	var req pathReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Path == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	snap, err := s.svc.RecomputeExpired(req.Path)
	if errors.Is(err, ownership.ErrNotFound) {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

type reviewReq struct {
	Path      string `json:"path"`
	Status    string `json:"status"`
	Note      string `json:"note"`
	ExpiresAt string `json:"expiresAt"`
}

func (s *Server) review(w http.ResponseWriter, r *http.Request) {
	var req reviewReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Path == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	ov, err := s.svc.Review(req.Path, req.Status, req.Note, req.ExpiresAt)
	if errors.Is(err, ownership.ErrNotFound) {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, ov)
}

func (s *Server) listOverrides(w http.ResponseWriter, r *http.Request) {
	ovs, version, err := s.svc.ListOverrides()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": version, "overrides": ovs})
}

func (s *Server) snapshots(w http.ResponseWriter, r *http.Request) {
	snaps, err := s.svc.Snapshots()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"snapshots": snaps})
}

func (s *Server) snapshot(w http.ResponseWriter, r *http.Request) {
	snap, err := s.svc.Snapshot(r.PathValue("id"))
	if errors.Is(err, ownership.ErrNotFound) {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}
