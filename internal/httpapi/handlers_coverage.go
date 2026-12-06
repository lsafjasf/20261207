package httpapi

import (
	"fmt"
	"net/http"

	"mutriage/domain"
)

type coverageRequest struct {
	File         domain.FileVersion `json:"file"`
	RunNumber    int                `json:"runNumber"`
	CoveredLines []int              `json:"coveredLines"`
}

func (s *Server) recordCoverage(w http.ResponseWriter, r *http.Request) {
	var req coverageRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	snap, uncovered, err := s.svc.RecordCoverage(req.File, req.RunNumber, req.CoveredLines)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"snapshot":  snap,
		"uncovered": uncovered,
	})
}

type fileQuery struct {
	Path    string
	Version string
	SHA256  string
}

func parseFileQuery(r *http.Request) fileQuery {
	return fileQuery{
		Path:    r.URL.Query().Get("path"),
		Version: r.URL.Query().Get("version"),
		SHA256:  r.URL.Query().Get("sha256"),
	}
}

func (q fileQuery) toFileVersion() domain.FileVersion {
	return domain.FileVersion{Path: q.Path, Version: q.Version, SHA256: q.SHA256}
}

func (s *Server) coverageHistory(w http.ResponseWriter, r *http.Request) {
	q := parseFileQuery(r)
	if q.Path == "" || q.Version == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("path and version query params are required"))
		return
	}
	writeJSON(w, http.StatusOK, s.svc.CoverageHistory(q.toFileVersion()))
}

func (s *Server) listUncovered(w http.ResponseWriter, r *http.Request) {
	q := parseFileQuery(r)
	if q.Path != "" && q.Version != "" {
		writeJSON(w, http.StatusOK, s.svc.UncoveredByVersion(q.toFileVersion()))
		return
	}
	writeJSON(w, http.StatusOK, s.svc.AllUncovered())
}

type uncoveredStateRequest struct {
	State  domain.TriageState `json:"state"`
	Reason string             `json:"reason"`
}

func (s *Server) setUncoveredState(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req uncoveredStateRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if !validTriageState(req.State) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid state %q", req.State))
		return
	}
	if err := s.svc.SetUncoveredState(id, req.State, req.Reason); err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id, "state": string(req.State)})
}

func (s *Server) weakAreas(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.WeakAreas())
}

func validTriageState(state domain.TriageState) bool {
	switch state {
	case domain.TriageOpen, domain.TriageIgnored, domain.TriageFixed, domain.TriageAccepted:
		return true
	default:
		return false
	}
}

func errBadRunNumber(raw string) error {
	return fmt.Errorf("invalid run number %q", raw)
}
