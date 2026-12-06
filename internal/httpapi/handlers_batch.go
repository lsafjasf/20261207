package httpapi

import "net/http"

func (s *Server) planReviews(w http.ResponseWriter, r *http.Request) {
	req := sourceReq{}
	if r.ContentLength != 0 {
		if err := decode(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	reviews, err := s.svc.PlanReviews()
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, reviews)
}

func (s *Server) listReviews(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Reviews())
}

type batchReq struct {
	Interface string `json:"interface"`
	Version   string `json:"version"`
}

func (s *Server) createBatch(w http.ResponseWriter, r *http.Request) {
	var req batchReq
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	batch, err := s.svc.CreateBatch(req.Interface, req.Version)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusCreated, batch)
}

func (s *Server) listBatches(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Batches())
}

func (s *Server) getBatch(w http.ResponseWriter, r *http.Request) {
	no, ok := parseID(w, r, "no")
	if !ok {
		return
	}
	batch, err := s.svc.Batch(no)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, batch)
}

func (s *Server) mergeBatch(w http.ResponseWriter, r *http.Request) {
	no, ok := parseID(w, r, "no")
	if !ok {
		return
	}
	req := sourceReq{}
	if r.ContentLength != 0 {
		if err := decode(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	batch, err := s.svc.MergeBatch(no, defaultSource(req.Source))
	if err != nil {
		// The batch remains archived as failed; surface the state, not a 500.
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": err.Error(),
			"batch": batch,
		})
		return
	}
	writeJSON(w, http.StatusOK, batch)
}

func (s *Server) listRollbacks(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.State().Rollbacks)
}

func (s *Server) listAdjustments(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.State().Adjustments)
}
