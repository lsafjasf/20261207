// Package server exposes archived run evidence and fluctuation summaries over
// HTTP using only the Go standard library.
package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"flaky-evidence/internal/engine"
	"flaky-evidence/internal/model"
	"flaky-evidence/internal/version"
)

type Options struct {
	ArchiveRoot    string
	ModuleDir      string
	CurrentVersion *model.CodeVersion
	Runner         *engine.Runner
	Now            func() time.Time
}

type Server struct {
	root    string
	now     func() time.Time
	runner  *engine.Runner
	current model.CodeVersion
	refresh func() (model.CodeVersion, error)
	mu      sync.Mutex
}

func New(opts Options) (*Server, error) {
	if opts.ArchiveRoot == "" {
		return nil, fmt.Errorf("archive root is required")
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	s := &Server{root: opts.ArchiveRoot, now: now, runner: opts.Runner}
	if opts.CurrentVersion != nil {
		s.current = *opts.CurrentVersion
		return s, nil
	}
	captured, err := version.Capture(moduleDir(opts.ModuleDir))
	if err != nil {
		return nil, err
	}
	s.current = captured
	s.refresh = func() (model.CodeVersion, error) { return version.Capture(moduleDir(opts.ModuleDir)) }
	return s, nil
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.get(mux, "/", s.handleRoot)
	s.get(mux, "/healthz", s.handleHealth)
	s.get(mux, "/api/healthz", s.handleHealth)
	s.get(mux, "/api/index", s.handleIndex)
	s.get(mux, "/api/verify", s.handleVerify)
	s.get(mux, "/verify", s.handleVerify)
	s.get(mux, "/api/campaigns", s.handleCampaignList)
	s.get(mux, "/campaigns", s.handleCampaignList)
	s.post(mux, "/api/campaigns", s.handleRunCampaign)
	s.get(mux, "/api/campaigns/{id}", s.handleCampaign)
	s.get(mux, "/campaigns/{id}", s.handleCampaign)
	s.get(mux, "/api/campaigns/{id}/attempts", s.handleAttempts)
	s.get(mux, "/campaigns/{id}/attempts", s.handleAttempts)
	s.get(mux, "/api/campaigns/{id}/attempts/{n}", s.handleAttempt)
	s.get(mux, "/campaigns/{id}/attempts/{n}", s.handleAttempt)
	s.get(mux, "/api/campaigns/{id}/fluctuation", s.handleFluctuation)
	s.get(mux, "/campaigns/{id}/fluctuation", s.handleFluctuation)
	s.get(mux, "/api/campaigns/{id}/repro", s.handleRepro)
	s.get(mux, "/campaigns/{id}/repro", s.handleRepro)
	s.get(mux, "/api/campaigns/{id}/dispositions", s.handleDispositions)
	s.post(mux, "/api/campaigns/{id}/dispositions", s.handleRecordDisposition)
	return mux
}

func (s *Server) Serve(addr string) error {
	httpServer := &http.Server{
		Addr:         addr,
		Handler:      s.Handler(),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
	}
	return httpServer.ListenAndServe()
}

func (s *Server) get(mux *http.ServeMux, pattern string, h http.HandlerFunc) {
	mux.HandleFunc("GET "+pattern, h)
}

func (s *Server) post(mux *http.ServeMux, pattern string, h http.HandlerFunc) {
	mux.HandleFunc("POST "+pattern, h)
}

func (s *Server) version() model.CodeVersion {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.refresh != nil {
		if cv, err := s.refresh(); err == nil {
			s.current = cv
		}
	}
	return s.current
}

func moduleDir(dir string) string {
	if dir == "" {
		return "."
	}
	return dir
}

func (s *Server) archivePath(id string) string {
	return filepath.Join(s.root, id)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]any{"error": err.Error(), "status": status})
}
