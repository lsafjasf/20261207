// Package httpapi exposes the preference-explainability service as a JSON API
// using only the Go standard library ServeMux (Go 1.22+ method/path
// patterns).
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"prefexplain/internal/domain"
	"prefexplain/internal/service"
	"prefexplain/internal/snapshot"
)

// Server bundles the service and HTTP handler.
type Server struct {
	svc *service.Service
	mux *http.ServeMux
}

// New builds the routed HTTP handler.
func New(svc *service.Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.routes()
	return s
}

// Handler returns the http.Handler.
func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.HandleFunc("GET /api/v1/tenants/{tenant}/preferences", s.handlePreferences)
	s.mux.HandleFunc("GET /api/v1/tenants/{tenant}/memory-versions", s.handleMemoryVersions)
	s.mux.HandleFunc("GET /api/v1/tenants/{tenant}/results", s.handleResults)
	s.mux.HandleFunc("GET /api/v1/tenants/{tenant}/reasons", s.handleReasons)
	s.mux.HandleFunc("GET /api/v1/tenants/{tenant}/snapshots", s.handleListSnapshots)
	s.mux.HandleFunc("POST /api/v1/tenants/{tenant}/preferences/{pref}/disable", s.handleDisable)
	s.mux.HandleFunc("POST /api/v1/tenants/{tenant}/preferences/{pref}/enable", s.handleEnable)
	s.mux.HandleFunc("DELETE /api/v1/tenants/{tenant}/preferences/{pref}", s.handleDelete)
	s.mux.HandleFunc("GET /api/v1/snapshots/{tenant}/{file}", s.handleGetSnapshot)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, err error) {
	var apiErr *domain.APIError
	if errors.As(err, &apiErr) {
		writeJSON(w, apiErr.Status, apiErr)
		return
	}
	writeJSON(w, http.StatusInternalServerError, domain.NewAPIError(500, "internal_error", err.Error()))
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "engine": "mock-rule-ranker/v1"})
}

func (s *Server) handlePreferences(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":   tenant,
		"preferences": s.svc.Preferences(tenant),
	})
}

func (s *Server) handleMemoryVersions(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	trail := s.svc.Trail(tenant)
	if len(trail) == 0 {
		writeError(w, domain.NewAPIError(404, "tenant_not_found", "unknown tenant "+tenant))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":       tenant,
		"memory_revision": len(trail),
		"memory_versions": s.svc.MemoryVersions(tenant),
		"revision_trail":  trail,
	})
}

func (s *Server) handleResults(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	result, err := s.svc.Results(tenant)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleReasons(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	statusFilter := r.URL.Query().Get("status")
	reasons := s.svc.Reasons(tenant, statusFilter)
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "reasons": reasons})
}

func (s *Server) handleDisable(w http.ResponseWriter, r *http.Request) {
	report, err := s.svc.Disable(r.PathValue("tenant"), r.PathValue("pref"), actorFrom(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleEnable(w http.ResponseWriter, r *http.Request) {
	report, err := s.svc.Enable(r.PathValue("tenant"), r.PathValue("pref"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	report, err := s.svc.Delete(r.PathValue("tenant"), r.PathValue("pref"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleListSnapshots(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	files, err := snapshot.ListJSON(s.svc.SnapshotRoot())
	if err != nil {
		writeError(w, err)
		return
	}
	root := s.svc.SnapshotRoot()
	var names []string
	for _, file := range files {
		rel, relErr := filepath.Rel(root, file)
		if relErr != nil {
			continue
		}
		relSlash := filepath.ToSlash(rel)
		if strings.HasPrefix(relSlash, "snapshots/"+tenant+"/") {
			names = append(names, filepath.Base(file))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "files": names})
}

func (s *Server) handleGetSnapshot(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	name := filepath.Base(r.PathValue("file"))
	if name == "." || name == string(filepath.Separator) || !strings.HasSuffix(name, ".json") {
		writeError(w, domain.NewAPIError(400, "invalid_snapshot_name", "snapshot file must be a .json basename"))
		return
	}
	tenantDir := filepath.Join(s.svc.SnapshotRoot(), "snapshots", tenant)
	full := filepath.Join(tenantDir, name)
	if !isWithin(tenantDir, full) {
		writeError(w, domain.NewAPIError(400, "invalid_snapshot_path", "snapshot path escapes tenant directory"))
		return
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		if os.IsNotExist(err) {
			writeError(w, domain.NewAPIError(404, "snapshot_not_found", name))
			return
		}
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func isWithin(base, target string) bool {
	rel, err := filepath.Rel(filepath.Clean(base), filepath.Clean(target))
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func actorFrom(r *http.Request) string {
	if actor := r.Header.Get("X-Actor-Id"); actor != "" {
		return actor
	}
	if actor := r.URL.Query().Get("actor"); actor != "" {
		return actor
	}
	return "api"
}
