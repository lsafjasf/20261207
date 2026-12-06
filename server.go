package main

import (
	"net/http"
	"time"
)

type Server struct {
	svc     *Service
	mux     *http.ServeMux
	handler http.Handler
}

func NewServer(svc *Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.registerGlobalRoutes()
	s.registerVersionedRoutes("v1")
	s.registerVersionedRoutes("v2")
	s.handler = withRecovery(withRequestLog(s.mux))
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

func (s *Server) Handler() http.Handler { return s }

func (s *Server) ListenAndServe(addr string) error {
	server := &http.Server{
		Addr:              addr,
		Handler:           s,
		ReadHeaderTimeout: 10 * time.Second,
	}
	return server.ListenAndServe()
}

func (s *Server) registerGlobalRoutes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.HandleFunc("GET /", s.handleRoot)
	s.mux.HandleFunc("GET /api/versions", s.handleVersions)
	s.mux.HandleFunc("GET /api/source-board/by-interface", s.handleSourceBoardByInterface)
}

func (s *Server) registerVersionedRoutes(version string) {
	prefix := "/api/" + version
	s.mux.HandleFunc("GET "+prefix+"/health", func(w http.ResponseWriter, r *http.Request) { s.handleAPIHealth(w, r, version) })

	s.mux.HandleFunc("POST "+prefix+"/projects", func(w http.ResponseWriter, r *http.Request) { s.handleCreateProject(w, r, version) })
	s.mux.HandleFunc("GET "+prefix+"/projects", func(w http.ResponseWriter, r *http.Request) { s.handleListProjects(w, r, version) })
	s.mux.HandleFunc("GET "+prefix+"/projects/{id}", func(w http.ResponseWriter, r *http.Request) { s.handleGetProject(w, r, version) })
	s.mux.HandleFunc("DELETE "+prefix+"/projects/{id}", func(w http.ResponseWriter, r *http.Request) { s.handleDeleteProject(w, r, version) })
	s.mux.HandleFunc("POST "+prefix+"/projects/{id}/delete", func(w http.ResponseWriter, r *http.Request) { s.handleDeleteProject(w, r, version) })

	s.mux.HandleFunc("POST "+prefix+"/mock/seed", func(w http.ResponseWriter, r *http.Request) { s.handleSeedMock(w, r, version) })
	s.mux.HandleFunc("GET "+prefix+"/mock/scenarios", func(w http.ResponseWriter, r *http.Request) { s.handleMockScenarios(w, r, version) })

	s.mux.HandleFunc("POST "+prefix+"/candidates", func(w http.ResponseWriter, r *http.Request) { s.handleCreateCandidate(w, r, version) })
	s.mux.HandleFunc("GET "+prefix+"/candidates", func(w http.ResponseWriter, r *http.Request) { s.handleListCandidates(w, r, version) })
	s.mux.HandleFunc("GET "+prefix+"/candidates/{id}", func(w http.ResponseWriter, r *http.Request) { s.handleGetCandidate(w, r, version) })
	s.mux.HandleFunc("POST "+prefix+"/candidates/{id}/merge", func(w http.ResponseWriter, r *http.Request) { s.handleMergeCandidate(w, r, version) })
	s.mux.HandleFunc("POST "+prefix+"/candidates/{id}/reject", func(w http.ResponseWriter, r *http.Request) { s.handleRejectCandidate(w, r, version) })

	s.mux.HandleFunc("GET "+prefix+"/memories", func(w http.ResponseWriter, r *http.Request) { s.handleListMemories(w, r, version) })
	s.mux.HandleFunc("GET "+prefix+"/memories/{id}", func(w http.ResponseWriter, r *http.Request) { s.handleGetMemory(w, r, version) })

	s.mux.HandleFunc("POST "+prefix+"/sessions", func(w http.ResponseWriter, r *http.Request) { s.handleCreateSession(w, r, version) })
	s.mux.HandleFunc("GET "+prefix+"/sessions/{id}", func(w http.ResponseWriter, r *http.Request) { s.handleGetSession(w, r, version) })
	s.mux.HandleFunc("GET "+prefix+"/sessions/{id}/preferences", func(w http.ResponseWriter, r *http.Request) { s.handleSessionPreferences(w, r, version) })

	s.mux.HandleFunc("POST "+prefix+"/cross-project-authorizations", func(w http.ResponseWriter, r *http.Request) { s.handleCreateAuthorization(w, r, version) })
	s.mux.HandleFunc("GET "+prefix+"/cross-project-authorizations", func(w http.ResponseWriter, r *http.Request) { s.handleListAuthorizations(w, r, version) })
	s.mux.HandleFunc("POST "+prefix+"/cross-project-authorizations/{id}/revoke", func(w http.ResponseWriter, r *http.Request) { s.handleRevokeAuthorization(w, r, version) })

	s.mux.HandleFunc("POST "+prefix+"/borrows", func(w http.ResponseWriter, r *http.Request) { s.handleBorrow(w, r, version) })
	s.mux.HandleFunc("GET "+prefix+"/borrows", func(w http.ResponseWriter, r *http.Request) { s.handleListBorrows(w, r, version) })

	s.mux.HandleFunc("POST "+prefix+"/snapshots/reference", func(w http.ResponseWriter, r *http.Request) { s.handleReferenceSnapshot(w, r, version) })
	s.mux.HandleFunc("GET "+prefix+"/snapshots", func(w http.ResponseWriter, r *http.Request) { s.handleListSnapshots(w, r, version) })
	s.mux.HandleFunc("GET "+prefix+"/snapshots/{id}", func(w http.ResponseWriter, r *http.Request) { s.handleGetSnapshot(w, r, version) })

	s.mux.HandleFunc("GET "+prefix+"/source-board", func(w http.ResponseWriter, r *http.Request) { s.handleSourceBoard(w, r, version) })
	s.mux.HandleFunc("GET "+prefix+"/failures", func(w http.ResponseWriter, r *http.Request) { s.handleListFailures(w, r, version) })
	s.mux.HandleFunc("GET "+prefix+"/audit", func(w http.ResponseWriter, r *http.Request) { s.handleListAudit(w, r, version) })
}
