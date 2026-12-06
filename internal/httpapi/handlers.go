package httpapi

import (
	"net/http"

	"github.com/lsafjasf/20261207/internal/service"
)

func (s *Server) handleAnalyzeMock(w http.ResponseWriter, r *http.Request) {
	mockID := r.PathValue("mockID")
	rep, v, err := s.svc.AnalyzeMock(mockID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": v, "report": rep})
}

func (s *Server) handleAnalyzeVersion(w http.ResponseWriter, r *http.Request) {
	rep, err := s.svc.AnalyzeVersion(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleReplace(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MockID string `json:"mock_id"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	newV, invalidated, staleCals, err := s.svc.ReplaceChart(req.MockID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"new_version":        newV,
		"invalidated":        invalidated,
		"calibrations_stale": staleCals,
		"chart_id":           r.PathValue("chartID"),
	})
}

func (s *Server) handleListReports(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"reports": s.svc.Store.ListReports()})
}

func (s *Server) handleGetReport(w http.ResponseWriter, r *http.Request) {
	rep, ok := s.svc.Store.GetReport(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "report not found")
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleListRegions(w http.ResponseWriter, r *http.Request) {
	versionID := r.URL.Query().Get("version_id")
	if versionID == "" {
		writeJSON(w, http.StatusOK, map[string]any{"regions": s.svc.Store.AllRegions()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version_id": versionID, "regions": s.svc.Store.ListRegions(versionID)})
}

func (s *Server) handleCalibrate(w http.ResponseWriter, r *http.Request) {
	var req service.AxisCalibrationRequest
	if !decodeBody(w, r, &req) {
		return
	}
	cal, err := s.svc.SubmitAxisCalibration(req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	status := http.StatusOK
	if cal.Status == "rejected" {
		status = http.StatusUnprocessableEntity
	}
	writeJSON(w, status, map[string]any{"calibration": cal})
}

func (s *Server) handleCorrectReading(w http.ResponseWriter, r *http.Request) {
	var req struct {
		VersionID string  `json:"version_id"`
		ReadingID string  `json:"reading_id"`
		Value     float64 `json:"value"`
		Operator  string  `json:"operator"`
		Reason    string  `json:"reason"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if req.ReadingID == "" || req.VersionID == "" {
		writeError(w, http.StatusBadRequest, "version_id and reading_id are required")
		return
	}
	cal, rep, err := s.svc.CorrectReading(req.VersionID, req.ReadingID, req.Value, req.Operator, req.Reason)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"calibration": cal, "report": rep})
}

func (s *Server) handleCreateInterpretation(w http.ResponseWriter, r *http.Request) {
	var req service.InterpretationRequest
	if !decodeBody(w, r, &req) {
		return
	}
	interp, err := s.svc.CreateInterpretation(req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, interp)
}

func (s *Server) handleListInterpretations(w http.ResponseWriter, r *http.Request) {
	chartID := r.URL.Query().Get("chart_id")
	writeJSON(w, http.StatusOK, map[string]any{"interpretations": s.svc.Store.ListInterpretations(chartID)})
}

func (s *Server) handleConclusions(w http.ResponseWriter, r *http.Request) {
	chartID := r.URL.Query().Get("chart_id")
	if chartID == "" {
		writeError(w, http.StatusBadRequest, "chart_id query parameter is required")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"chart_id":    chartID,
		"conclusions": s.svc.Store.CurrentInterpretations(chartID),
	})
}
