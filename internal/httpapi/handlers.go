package httpapi

import (
	"encoding/json"
	"io"
	"net/http"

	"code-routing/internal/domain"
	"code-routing/internal/routing"
)

func decodeBody(r *http.Request, v any) error {
	defer r.Body.Close()
	data, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, v)
}

func countOpenGaps(gaps []*domain.Gap) int {
	n := 0
	for _, gap := range gaps {
		if gap.Status == domain.GapOpen {
			n++
		}
	}
	return n
}

func (s *Server) createQuery(w http.ResponseWriter, r *http.Request) {
	var req routing.QueryRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	record, err := s.svc.Route(req)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, record)
}

func (s *Server) listQueries(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Queries())
}

func (s *Server) getQuery(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	for _, query := range s.svc.Queries() {
		if query.ID == id {
			writeJSON(w, http.StatusOK, query)
			return
		}
	}
	writeError(w, http.StatusNotFound, "not_found", "query "+id+" not found")
}

func (s *Server) listQuestions(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Questions())
}

func (s *Server) listRepositories(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Repositories())
}

func (s *Server) listFragments(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Fragments())
}

func (s *Server) listReferences(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.References())
}

func (s *Server) listGaps(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Gaps())
}

func (s *Server) resolveGap(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Resolution string `json:"resolution"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	gap, err := s.svc.ResolveGap(r.PathValue("id"), body.Resolution)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, gap)
}
