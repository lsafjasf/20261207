package httpapi

import (
	"net/http"

	"memorytrace/internal/service"
)

func (s *Server) listSources(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Sources())
}

func (s *Server) getSource(w http.ResponseWriter, r *http.Request) {
	src, ok := s.svc.Source(r.PathValue("id"))
	if !ok {
		writeError(w, service.ErrNotFound)
		return
	}
	writeJSON(w, http.StatusOK, src)
}

func (s *Server) deleteSource(w http.ResponseWriter, r *http.Request) {
	var req service.SourceDeleteRequest
	if err := decodeJSON(r, &req, true); err != nil {
		writeError(w, err)
		return
	}
	result, err := s.svc.DeleteSource(r.PathValue("id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) listMemories(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Memories(queryBool(r, "include_revoked")))
}

func (s *Server) getMemory(w http.ResponseWriter, r *http.Request) {
	mem, ok := s.svc.Memory(r.PathValue("id"))
	if !ok {
		writeError(w, service.ErrNotFound)
		return
	}
	writeJSON(w, http.StatusOK, mem)
}

func (s *Server) addMemory(w http.ResponseWriter, r *http.Request) {
	var body struct {
		service.AddMemoryRequest
		Actor string `json:"actor"`
	}
	if err := decodeJSON(r, &body, false); err != nil {
		writeError(w, err)
		return
	}
	mem, err := s.svc.AddMemory(body.Actor, body.AddMemoryRequest)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, mem)
}

func (s *Server) revokeMemory(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Actor  string `json:"actor"`
		Reason string `json:"reason"`
	}
	if err := decodeJSON(r, &body, true); err != nil {
		writeError(w, err)
		return
	}
	result, err := s.svc.RevokeMemory(r.PathValue("id"), body.Actor, body.Reason)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) listLeases(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Leases())
}

func (s *Server) recall(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Question string `json:"question"`
	}
	if err := decodeJSON(r, &body, false); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.svc.Recall(body.Question))
}

func (s *Server) listArchives(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Archives())
}

func (s *Server) listRegenerations(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Regenerations())
}

func (s *Server) listReviews(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Reviews())
}

func (s *Server) listAudit(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.AuditEvents())
}
