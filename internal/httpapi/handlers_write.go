package httpapi

import (
	"errors"
	"net/http"

	"datasetreview/internal/review"
)

func (s *Server) arbitrate(w http.ResponseWriter, r *http.Request) {
	var req review.ArbitrationRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	smp, err := s.svc.Arbitrate(r.PathValue("id"), req)
	if err != nil {
		s.writeArbitrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, smp)
}

type sensitiveRequest struct {
	Actor   string   `json:"actor"`
	Reasons []string `json:"reasons"`
}

func (s *Server) markSensitive(w http.ResponseWriter, r *http.Request) {
	var req sensitiveRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	smp, err := s.svc.MarkSensitive(r.PathValue("id"), req.Actor, req.Reasons)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, smp)
}

type recategorizeRequest struct {
	Actor    string `json:"actor"`
	Category string `json:"category"`
}

func (s *Server) recategorize(w http.ResponseWriter, r *http.Request) {
	var req recategorizeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	smp, err := s.svc.Recategorize(r.PathValue("id"), req.Actor, req.Category)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, smp)
}

func (s *Server) writeArbitrationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, review.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, review.ErrNotDisputed):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, review.ErrMissingActor), errors.Is(err, review.ErrBadDecision):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}
