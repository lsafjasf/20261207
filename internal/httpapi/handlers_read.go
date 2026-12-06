package httpapi

import (
	"errors"
	"net/http"

	"datasetreview/internal/review"
)

func (s *Server) gaps(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.CoverageGaps())
}

func (s *Server) disputes(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"disputes": s.svc.ReviewableDisputes(),
	})
}

func (s *Server) listSamples(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	samples := s.svc.List(review.ListFilter{
		Category: q.Get("category"),
		Source:   q.Get("source"),
		Status:   q.Get("status"),
	})
	writeJSON(w, http.StatusOK, map[string]any{"samples": samples})
}

func (s *Server) getSample(w http.ResponseWriter, r *http.Request) {
	smp, err := s.svc.Get(r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, smp)
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	smp, err := s.svc.Get(r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sampleId": smp.ID,
		"history":  smp.History,
	})
}

func (s *Server) bboxes(w http.ResponseWriter, r *http.Request) {
	boxes, err := s.svc.MockBBoxes(r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sampleId": r.PathValue("id"),
		"source":   "local-mock",
		"bboxes":   boxes,
	})
}

func (s *Server) duplicates(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"clusters": s.svc.Clusters(),
	})
}

func (s *Server) recluster(w http.ResponseWriter, _ *http.Request) {
	clusters := s.svc.Recluster()
	writeJSON(w, http.StatusOK, map[string]any{"clusters": clusters})
}

func (s *Server) trainingExport(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"excludedRule": "quarantined",
		"entries":      s.svc.TrainingSet(),
	})
}

func (s *Server) quarantine(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"quarantine": s.svc.Quarantine(),
	})
}

func (s *Server) writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, review.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, review.ErrNotDisputed):
		writeError(w, http.StatusConflict, err.Error())
	default:
		writeError(w, http.StatusBadRequest, err.Error())
	}
}
