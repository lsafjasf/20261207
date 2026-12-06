package httpapi

import "net/http"

type ignoreRequest struct {
	Reason      string `json:"reason"`
	TestVersion string `json:"testVersion"`
	Actor       string `json:"actor"`
}

type actorRequest struct {
	Actor string `json:"actor"`
}

func (s *Server) listTriage(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.ListTriage())
}

func (s *Server) getTriage(w http.ResponseWriter, r *http.Request) {
	record, err := s.svc.GetTriage(r.PathValue("mutantId"))
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, record)
}

func (s *Server) openTriage(w http.ResponseWriter, r *http.Request) {
	record, err := s.svc.OpenTriage(r.PathValue("mutantId"))
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, record)
}

func (s *Server) ignoreTriage(w http.ResponseWriter, r *http.Request) {
	var req ignoreRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	record, err := s.svc.IgnoreTriage(
		r.PathValue("mutantId"), req.Reason, req.TestVersion, req.Actor)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, record)
}

func (s *Server) fixTriage(w http.ResponseWriter, r *http.Request) {
	var req actorRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	record, err := s.svc.FixTriage(r.PathValue("mutantId"), req.Actor)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, record)
}

func (s *Server) acceptTriage(w http.ResponseWriter, r *http.Request) {
	var req actorRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	record, err := s.svc.AcceptTriage(r.PathValue("mutantId"), req.Actor)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, record)
}

func (s *Server) archiveTriage(w http.ResponseWriter, r *http.Request) {
	record, err := s.svc.ArchiveIgnore(r.PathValue("mutantId"))
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, record)
}

func (s *Server) getArchive(w http.ResponseWriter, _ *http.Request) {
	archive, found, err := s.svc.LoadArchive()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if !found {
		writeJSON(w, http.StatusOK, map[string]any{"records": []any{}})
		return
	}
	writeJSON(w, http.StatusOK, archive)
}
