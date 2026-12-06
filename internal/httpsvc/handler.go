// Package httpsvc exposes the rebind engine through a standard-library HTTP
// JSON API.
package httpsvc

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"imagerebind/internal/rebind"
	"imagerebind/internal/registry"
)

// Service holds the HTTP routes for one engine.
type Service struct {
	engine *rebind.Engine
	mux    *http.ServeMux
}

// New constructs the service and registers all routes.
func New(engine *rebind.Engine) *Service {
	s := &Service{engine: engine, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /health", s.health)
	s.mux.HandleFunc("GET /v1/images", s.listImages)
	s.mux.HandleFunc("POST /v1/images", s.registerImage)
	s.mux.HandleFunc("GET /v1/images/{id}", s.getImage)
	s.mux.HandleFunc("POST /v1/images/{id}/versions", s.addVersion)
	s.mux.HandleFunc("POST /v1/images/{id}/regions", s.addRegion)
	s.mux.HandleFunc("POST /v1/images/{id}/regions/{regionId}/lock", s.setLock)
	s.mux.HandleFunc("POST /v1/images/{id}/regions/{regionId}/confirm", s.confirm)
	return s
}

// ListenAndServe starts the HTTP listener.
func (s *Service) ListenAndServe(addr string) error {
	return http.ListenAndServe(addr, s.mux)
}

// ServeHTTP allows the service to be used directly by httptest servers.
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Service) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Service) listImages(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"images": s.engine.Store.ListImages()})
}

func (s *Service) getImage(w http.ResponseWriter, r *http.Request) {
	img, err := s.engine.Store.GetImage(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, img)
}

type regionRequest struct {
	ID      string        `json:"id"`
	Label   string        `json:"label"`
	Version int           `json:"version"`
	Rect    registry.Rect `json:"rect"`
	Locked  bool          `json:"locked"`
}

func (s *Service) addRegion(w http.ResponseWriter, r *http.Request) {
	var req regionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	region, err := s.engine.Store.AddRegion(r.PathValue("id"), req.ID, req.Label, req.Version, req.Rect, req.Locked)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.engine.Store.Persist(); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, region)
}

type lockRequest struct {
	Locked bool   `json:"locked"`
	Reason string `json:"reason"`
}

func (s *Service) setLock(w http.ResponseWriter, r *http.Request) {
	var req lockRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	region, err := s.engine.Store.SetLock(r.PathValue("id"), r.PathValue("regionId"),
		req.Locked, req.Reason)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.engine.Store.Persist(); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, region)
}

type confirmRequest struct {
	Accept bool          `json:"accept"`
	Rect   registry.Rect `json:"rect"`
	Reason string        `json:"reason"`
}

func (s *Service) confirm(w http.ResponseWriter, r *http.Request) {
	var req confirmRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	region, err := s.engine.Confirm(r.PathValue("id"), r.PathValue("regionId"),
		req.Accept, req.Rect, req.Reason)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, region)
}

func decodeJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	if errors.Is(err, registry.ErrNotFound) || strings.Contains(err.Error(), "not found") {
		status = http.StatusNotFound
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
