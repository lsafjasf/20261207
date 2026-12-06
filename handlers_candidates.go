package main

import "net/http"

func candidateQueryFilter(r *http.Request, actor Actor) CandidateFilter {
	userID := r.URL.Query().Get("userId")
	if userID == "" {
		userID = actor.UserID
	}
	return CandidateFilter{
		UserID:         userID,
		ProjectID:      r.URL.Query().Get("projectId"),
		Purpose:        r.URL.Query().Get("purpose"),
		Status:         r.URL.Query().Get("status"),
		IncludeExpired: queryBool(r, "includeExpired", false),
	}
}

func (s *Server) handleCreateCandidate(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	var req CreateCandidateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeServiceError(w, err)
		return
	}
	candidate, err := s.svc.CreateCandidate(actor, req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"apiVersion": version, "candidate": CandidateView(candidate, actor, s.svc.Now())})
}

func (s *Server) handleListCandidates(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	if err := RequirePermission(actor, PermissionCandidateRead); err != nil {
		writeServiceError(w, err)
		return
	}
	filter := candidateQueryFilter(r, actor)
	candidates := s.svc.ListCandidates(filter)
	now := s.svc.Now()
	views := make([]map[string]any, 0, len(candidates))
	for _, candidate := range candidates {
		views = append(views, CandidateView(candidate, actor, now))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"apiVersion": version,
		"filter":     filter,
		"count":      len(views),
		"candidates": views,
	})
}

func (s *Server) handleGetCandidate(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	candidate, err := s.svc.GetCandidate(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"apiVersion": version, "candidate": CandidateView(candidate, actor, s.svc.Now())})
}

func (s *Server) handleMergeCandidate(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	req := DecisionRequest{}
	if r.ContentLength != 0 {
		if err := decodeJSON(w, r, &req); err != nil {
			writeServiceError(w, err)
			return
		}
	}
	result, err := s.svc.MergeCandidate(actor, version, r.PathValue("id"), req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	now := s.svc.Now()
	response := map[string]any{
		"apiVersion": version,
		"action":     "merge",
		"candidate":  CandidateView(result.Candidate, actor, now),
		"snapshot":   result.Snapshot,
	}
	if result.Memory != nil {
		response["memory"] = MemoryView(*result.Memory, actor, now)
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleRejectCandidate(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	req := DecisionRequest{}
	if r.ContentLength != 0 {
		if err := decodeJSON(w, r, &req); err != nil {
			writeServiceError(w, err)
			return
		}
	}
	result, err := s.svc.RejectCandidate(actor, version, r.PathValue("id"), req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"apiVersion": version,
		"action":     "reject",
		"candidate":  CandidateView(result.Candidate, actor, s.svc.Now()),
		"snapshot":   result.Snapshot,
	})
}

func (s *Server) handleListMemories(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	if err := RequirePermission(actor, PermissionMemoryRead); err != nil {
		writeServiceError(w, err)
		return
	}
	userID := r.URL.Query().Get("userId")
	if userID == "" {
		userID = actor.UserID
	}
	memories := s.svc.ListMemories(MemoryFilter{
		UserID:    userID,
		ProjectID: r.URL.Query().Get("projectId"),
		Purpose:   r.URL.Query().Get("purpose"),
		Status:    r.URL.Query().Get("status"),
	})
	now := s.svc.Now()
	views := make([]map[string]any, 0, len(memories))
	for _, memory := range memories {
		views = append(views, MemoryView(memory, actor, now))
	}
	writeJSON(w, http.StatusOK, map[string]any{"apiVersion": version, "count": len(views), "memories": views})
}

func (s *Server) handleGetMemory(w http.ResponseWriter, r *http.Request, version string) {
	actor := actorFromRequest(r)
	memory, err := s.svc.GetMemory(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"apiVersion": version, "memory": MemoryView(memory, actor, s.svc.Now())})
}
