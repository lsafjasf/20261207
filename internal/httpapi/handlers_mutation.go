package httpapi

import (
	"net/http"
	"strconv"

	"mutriage/domain"
)

func (s *Server) listChanges(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.ListChanges())
}

func (s *Server) registerChange(w http.ResponseWriter, r *http.Request) {
	var c domain.Change
	if err := decode(r, &c); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.svc.RegisterChange(c); err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) listMutants(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.ListMutants())
}

func (s *Server) addMutant(w http.ResponseWriter, r *http.Request) {
	var m domain.Mutant
	if err := decode(r, &m); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.svc.AddMutant(m); err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, m)
}

func (s *Server) mutationHistory(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	history, err := s.svc.MutationHistory(id)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, history)
}

type startRunRequest struct {
	TestVersion string `json:"testVersion"`
	Note        string `json:"note"`
}

func (s *Server) startRun(w http.ResponseWriter, r *http.Request) {
	var req startRunRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	run, err := s.svc.StartRun(req.TestVersion, req.Note)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, run)
}

func (s *Server) latestRun(w http.ResponseWriter, _ *http.Request) {
	run, err := s.svc.LatestRun()
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, run)
}

type runMutantRequest struct {
	MutantID string `json:"mutantId"`
}

func (s *Server) runMutant(w http.ResponseWriter, r *http.Request) {
	number, ok := parseRunNumber(w, r)
	if !ok {
		return
	}
	var req runMutantRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	result, err := s.svc.RunMutant(req.MutantID, number)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) runAll(w http.ResponseWriter, r *http.Request) {
	number, ok := parseRunNumber(w, r)
	if !ok {
		return
	}
	executed, skipped, err := s.svc.RunAll(number)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"executed": executed,
		"skipped":  skipped,
	})
}

func parseRunNumber(w http.ResponseWriter, r *http.Request) (int, bool) {
	number, err := strconv.Atoi(r.PathValue("number"))
	if err != nil || number <= 0 {
		writeError(w, http.StatusBadRequest, errBadRunNumber(r.PathValue("number")))
		return 0, false
	}
	return number, true
}
