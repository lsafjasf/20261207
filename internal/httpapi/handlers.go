package httpapi

import (
	"net/http"

	"commitd/internal/commit"
)

type refreshReq struct {
	Repo string `json:"repo"`
}

func (s *Server) refreshChanges(w http.ResponseWriter, r *http.Request) {
	var in refreshReq
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	if in.Repo == "" {
		in.Repo = "default"
	}
	units, err := s.svc.RefreshChanges(in.Repo)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"changeUnits": units})
}

func (s *Server) listChanges(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"changeUnits": s.svc.ListChangeUnits()})
}

type candidatesReq struct {
	ChangeUnitIDs [][]string `json:"changeUnitIds"`
}

func (s *Server) generateCandidates(w http.ResponseWriter, r *http.Request) {
	var in candidatesReq
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	cands, err := s.svc.GenerateCandidates(in.ChangeUnitIDs)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"candidates": cands})
}

func (s *Server) listCandidates(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"candidates": s.svc.ListCandidates()})
}

func (s *Server) createProposal(w http.ResponseWriter, r *http.Request) {
	var in commit.CreateProposalInput
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	p, err := s.svc.CreateProposal(in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) listProposals(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"proposals": s.svc.ListProposals()})
}

func (s *Server) getProposal(w http.ResponseWriter, r *http.Request) {
	p, err := s.svc.GetProposal(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) editSegment(w http.ResponseWriter, r *http.Request) {
	var in commit.EditSegmentInput
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	p, err := s.svc.EditSegment(r.PathValue("id"), r.PathValue("seg"), in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) segmentHistory(w http.ResponseWriter, r *http.Request) {
	versions, err := s.svc.SegmentHistory(r.PathValue("id"), r.PathValue("seg"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"segment": r.PathValue("seg"), "versions": versions})
}
