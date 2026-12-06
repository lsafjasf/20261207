package main

import "net/http"

func (s *Server) handleCreateAuthorization(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	var req CreateAuthorizationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeServiceError(w, err)
		return
	}
	result, err := s.svc.CreateCrossProjectAuthorization(actor, version, req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"apiVersion":    version,
		"authorization": AuthorizationView(result.Authorization, actor, s.svc.Now()),
		"snapshot":      result.Snapshot,
	})
}

func (s *Server) handleListAuthorizations(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	authorizations := s.svc.ListAuthorizations()
	now := s.svc.Now()
	views := make([]map[string]any, 0, len(authorizations))
	for _, auth := range authorizations {
		views = append(views, AuthorizationView(auth, actor, now))
	}
	writeJSON(w, http.StatusOK, map[string]any{"apiVersion": version, "count": len(views), "authorizations": views})
}

func (s *Server) handleRevokeAuthorization(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	req := DecisionRequest{}
	if r.ContentLength != 0 {
		if err := decodeJSON(w, r, &req); err != nil {
			writeServiceError(w, err)
			return
		}
	}
	result, err := s.svc.RevokeAuthorization(actor, r.PathValue("id"), req.Reason, version)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"apiVersion":    version,
		"authorization": AuthorizationView(result.Authorization, actor, s.svc.Now()),
		"snapshot":      result.Snapshot,
	})
}

func (s *Server) handleBorrow(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	var req BorrowRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeServiceError(w, err)
		return
	}
	result, err := s.svc.BorrowPreferences(actor, version, req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	now := s.svc.Now()
	memories := make([]map[string]any, 0, len(result.Memories))
	for _, memory := range result.Memories {
		memories = append(memories, MemoryView(memory, actor, now))
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"apiVersion":    version,
		"authorization": AuthorizationView(result.Authorization, actor, now),
		"memories":      memories,
		"created":       result.Created,
		"snapshot":      result.Snapshot,
	})
}

func (s *Server) handleListBorrows(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	memories := s.svc.ListMemories(MemoryFilter{})
	now := s.svc.Now()
	borrowed := make([]map[string]any, 0)
	for _, memory := range memories {
		if memory.BorrowAuthorizationID == "" {
			continue
		}
		borrowed = append(borrowed, MemoryView(memory, actor, now))
	}
	writeJSON(w, http.StatusOK, map[string]any{"apiVersion": version, "count": len(borrowed), "borrowedMemories": borrowed})
}
