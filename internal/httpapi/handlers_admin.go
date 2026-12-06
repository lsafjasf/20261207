package httpapi

import (
	"net/http"

	"code-routing/internal/routing"
)

func (s *Server) listLeases(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Leases())
}

func (s *Server) acquireLease(w http.ResponseWriter, r *http.Request) {
	var req routing.AcquireLeaseRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	lease, err := s.svc.AcquireLease(req)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, lease)
}

func (s *Server) releaseLease(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Holder string `json:"holder"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	lease, err := s.svc.ReleaseLease(r.PathValue("id"), body.Holder)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, lease)
}

func (s *Server) sweepLeases(w http.ResponseWriter, _ *http.Request) {
	expired, err := s.svc.SweepExpiredLeases()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"expired": expired})
}

func (s *Server) revokeRepo(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Reason string `json:"reason"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	result, err := s.svc.RevokeRepository(r.PathValue("id"), body.Reason)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) grantRepo(w http.ResponseWriter, r *http.Request) {
	repo, err := s.svc.GrantRepository(r.PathValue("id"))
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, repo)
}

func (s *Server) permissionEvents(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.PermissionEvents())
}

func (s *Server) reconcile(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Reconcile())
}
