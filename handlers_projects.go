package main

import (
	"net/http"
)

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	var req CreateProjectRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeServiceError(w, err)
		return
	}
	project, err := s.svc.CreateProject(actor, req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"apiVersion": version, "project": ProjectView(project, actor)})
}

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	if err := RequirePermission(actor, PermissionProjectRead); err != nil {
		writeServiceError(w, err)
		return
	}
	projects := s.svc.ListProjects(actor)
	views := make([]map[string]any, 0, len(projects))
	for _, project := range projects {
		views = append(views, ProjectView(project, actor))
	}
	writeJSON(w, http.StatusOK, map[string]any{"apiVersion": version, "count": len(views), "projects": views})
}

func (s *Server) handleGetProject(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	project, err := s.svc.GetProject(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"apiVersion": version, "project": ProjectView(project, actor)})
}

func (s *Server) handleDeleteProject(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	req := DeleteProjectRequest{}
	if r.Body != nil && r.ContentLength != 0 {
		if err := decodeJSON(w, r, &req); err != nil {
			writeServiceError(w, err)
			return
		}
	}
	result, err := s.svc.DeleteProject(actor, r.PathValue("id"), req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"apiVersion": version,
		"result":     result,
		"message":    "project deleted; linked preferences invalidated and failure reasons recorded",
	})
}

func (s *Server) handleSeedMock(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	if err := RequirePermission(actor, PermissionMockSeed); err != nil {
		writeServiceError(w, err)
		return
	}
	added, err := s.svc.SeedMock(actor)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"apiVersion": version, "added": added, "seeded": true, "scenario": "opposite-indent"})
}

func (s *Server) handleMockScenarios(w http.ResponseWriter, r *http.Request, version string) {
	writeJSON(w, http.StatusOK, map[string]any{"apiVersion": version, "scenarios": MockScenarios()})
}
