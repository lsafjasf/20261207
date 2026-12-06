package httpapi

import (
	"net/http"
	"time"
)

func (s *Server) generateCandidates(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LeaseID string `json:"leaseId"`
	}
	_ = decode(r, &req)
	res, err := s.svc.GenerateCandidates(r.PathValue("id"), req.LeaseID)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) decideCandidate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Accept bool `json:"accept"`
	}
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	c, err := s.svc.DecideCandidate(r.PathValue("id"), r.PathValue("candId"), req.Accept)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) reassign(w http.ResponseWriter, r *http.Request) {
	var req reassignBody
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	rev, err := s.svc.Reassign(buildReassignReq(r.PathValue("id"), req))
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rev)
}

func (s *Server) acquireLease(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ResourceID string `json:"resourceId"`
		Holder     string `json:"holder"`
		TTLSeconds int    `json:"ttlSeconds"`
	}
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	l, err := s.svc.AcquireLease(req.ResourceID, req.Holder, time.Duration(req.TTLSeconds)*time.Second)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, l)
}

func (s *Server) releaseLease(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Holder string `json:"holder"`
	}
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	l, err := s.svc.ReleaseLease(r.PathValue("id"), req.Holder)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (s *Server) listLeases(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Leases())
}

func (s *Server) createCheckpoint(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Reason string `json:"reason"`
	}
	_ = decode(r, &req)
	cp, err := s.svc.CreateCheckpoint(req.Reason)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, cp)
}

func (s *Server) listCheckpoints(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Checkpoints())
}

func (s *Server) restoreCheckpoint(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Actor  string `json:"actor"`
		Reason string `json:"reason"`
	}
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	revs, err := s.svc.RestoreCheckpoint(r.PathValue("id"), req.Actor, req.Reason)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"revisions": revs, "count": len(revs)})
}

func (s *Server) listRevisions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Revisions())
}

func (s *Server) listSummaries(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Summaries())
}

func (s *Server) listBatches(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Batches())
}
