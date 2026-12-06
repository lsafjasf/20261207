package main

import "net/http"

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"service": ServiceName,
		"time":    s.svc.Now(),
	})
}

func (s *Server) handleAPIHealth(w http.ResponseWriter, r *http.Request, version string) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":      "ok",
		"service":     ServiceName,
		"apiVersion":  version,
		"current":     CurrentAPIVers == version,
		"time":        s.svc.Now(),
		"permissions": permissionsForRole(ActorFromRequest(r).Role),
	})
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		writeServiceError(w, NewAPIError(http.StatusNotFound, "not_found", "route does not exist"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"service":     ServiceName,
		"description": "Project/purpose/validity isolated preference candidate service",
		"apiVersions": []string{"v1", "v2"},
		"endpoints": []string{
			"/healthz",
			"/api/versions",
			"/api/v1/source-board",
			"/api/v2/source-board",
			"/api/source-board/by-interface",
		},
	})
}

func (s *Server) handleVersions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service": ServiceName,
		"current": CurrentAPIVers,
		"interfaceVersions": []map[string]any{
			{
				"version":            "v1",
				"prefix":             "/api/v1",
				"status":             "supported",
				"sourcePresentation": "grouped-source-objects",
				"parallelSources":    false,
			},
			{
				"version":            "v2",
				"prefix":             "/api/v2",
				"status":             "stable",
				"sourcePresentation": "side-by-side-sources",
				"parallelSources":    true,
			},
		},
		"isolationKeys": []string{"userId", "projectId", "purpose", "validity"},
	})
}

func boardFilterFromRequest(r *http.Request, actor Actor) SourceBoardFilter {
	return SourceBoardFilter{
		UserID:          r.URL.Query().Get("userId"),
		ProjectID:       r.URL.Query().Get("projectId"),
		Purpose:         r.URL.Query().Get("purpose"),
		IncludeInactive: queryBool(r, "includeInactive", false),
	}
}

func (s *Server) handleSourceBoard(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	filter := boardFilterFromRequest(r, actor)
	board, err := s.svc.BuildSourceBoard(actor, version, filter)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	presentation := "grouped-source-objects"
	if version == "v2" {
		presentation = "side-by-side-sources"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"apiVersion":         version,
		"sourcePresentation": presentation,
		"sourceColumns":      []string{"projectId", "projectName", "entityType", "key", "value", "status", "effectiveStatus", "validity", "source"},
		"board":              board,
	})
}

func (s *Server) handleSourceBoardByInterface(w http.ResponseWriter, r *http.Request) {
	actor := actorFromRequest(r)
	filter := boardFilterFromRequest(r, actor)
	v1Board, err := s.svc.BuildSourceBoard(actor, "v1", filter)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	v2Board, err := s.svc.BuildSourceBoard(actor, "v2", filter)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"service": ServiceName,
		"filter":  filter,
		"interfaces": []map[string]any{
			{"version": "v1", "path": "/api/v1/source-board", "presentation": "grouped-source-objects", "board": v1Board},
			{"version": "v2", "path": "/api/v2/source-board", "presentation": "side-by-side-sources", "board": v2Board},
		},
	})
}
