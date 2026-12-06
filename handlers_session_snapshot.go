package main

import "net/http"

func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	var req CreateSessionRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeServiceError(w, err)
		return
	}
	session, err := s.svc.CreateSession(actor, req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"apiVersion": version, "session": session})
}

func (s *Server) handleGetSession(w http.ResponseWriter, r *http.Request, version string) {
	session, err := s.svc.GetSession(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"apiVersion": version, "session": session})
}

func (s *Server) handleSessionPreferences(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	if err := RequirePermission(actor, PermissionSessionRead); err != nil {
		writeServiceError(w, err)
		return
	}
	session, preferences, err := s.svc.SessionPreferences(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	now := s.svc.Now()
	views := make([]map[string]any, 0, len(preferences))
	for _, memory := range preferences {
		views = append(views, MemoryView(memory, actor, now))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"apiVersion":      version,
		"session":         session,
		"count":           len(views),
		"preferences":     views,
		"isolationNotice": "Only exact userId/projectId/purpose and currently valid memories are returned; unrelated projects are never inherited.",
	})
}

func (s *Server) handleReferenceSnapshot(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	var req ReferenceSnapshotRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeServiceError(w, err)
		return
	}
	result, err := s.svc.CreateReferenceSnapshot(actor, version, req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"apiVersion": version,
		"snapshot":   result.Snapshot,
		"itemCount":  result.ItemCount,
		"message":    "permission-scoped JSON snapshot written",
	})
}

func (s *Server) handleListSnapshots(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	if err := RequirePermission(actor, PermissionSnapshotRead); err != nil {
		writeServiceError(w, err)
		return
	}
	records := s.svc.ListSnapshots()
	writeJSON(w, http.StatusOK, map[string]any{"apiVersion": version, "count": len(records), "snapshots": records})
}

func (s *Server) handleGetSnapshot(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	if err := RequirePermission(actor, PermissionSnapshotRead); err != nil {
		writeServiceError(w, err)
		return
	}
	record, file, err := s.svc.GetSnapshot(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"apiVersion": version, "snapshot": record, "content": file})
}

func (s *Server) handleListFailures(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	if err := RequirePermission(actor, PermissionFailureRead); err != nil {
		writeServiceError(w, err)
		return
	}
	records := s.svc.ListFailures(actor, r.URL.Query().Get("projectId"), r.URL.Query().Get("reason"))
	writeJSON(w, http.StatusOK, map[string]any{"apiVersion": version, "count": len(records), "failures": records})
}

func (s *Server) handleListAudit(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	if err := RequirePermission(actor, PermissionAuditRead); err != nil {
		writeServiceError(w, err)
		return
	}
	events := s.svc.ListAudit(actor)
	writeJSON(w, http.StatusOK, map[string]any{"apiVersion": version, "count": len(events), "audit": events})
}
