package httpapi

import (
	"net/http"

	"commitd/internal/commit"
)

func (s *Server) submitReview(w http.ResponseWriter, r *http.Request) {
	var in commit.ReviewInput
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	p, err := s.svc.SubmitReview(r.PathValue("id"), in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) reviewTrail(w http.ResponseWriter, r *http.Request) {
	trail, err := s.svc.ReviewTrail(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reviewTrail": trail})
}

func (s *Server) archive(w http.ResponseWriter, r *http.Request) {
	archive, err := s.svc.Archive(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, archive)
}

func (s *Server) getArchive(w http.ResponseWriter, _ *http.Request) {
	archive, err := s.svc.LoadArchive()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, archive)
}

type mergeReq struct {
	ProposalIDs []string `json:"proposalIds"`
}

func (s *Server) merge(w http.ResponseWriter, r *http.Request) {
	var in mergeReq
	if err := decode(r, &in); err != nil {
		writeError(w, err)
		return
	}
	merged, err := s.svc.Merge(in.ProposalIDs)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, merged)
}

func (s *Server) getMerged(w http.ResponseWriter, r *http.Request) {
	merged, err := s.svc.GetMerged(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, merged)
}

func (s *Server) verifyMerged(w http.ResponseWriter, r *http.Request) {
	report, err := s.svc.VerifyMerged(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}
