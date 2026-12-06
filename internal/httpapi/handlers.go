package httpapi

import (
	"net/http"

	"notescribe/internal/model"
)

type confirmRequest struct {
	Candidate string `json:"candidate"`
}

type annotateRequest struct {
	Annotation string `json:"annotation"`
}

type manualRequest struct {
	Value string     `json:"value"`
	BBox  model.BBox `json:"bbox"`
}

type failureRequest struct {
	Status string `json:"status"`
}

func (s *Server) listPages(w http.ResponseWriter, r *http.Request) {
	u, ok := requireUser(w, r)
	if !ok {
		return
	}
	pages, err := s.svc.ListPages(u)
	if err != nil {
		mapServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pages)
}

func (s *Server) seed(w http.ResponseWriter, r *http.Request) {
	u, ok := requireUser(w, r)
	if !ok {
		return
	}
	pages, err := s.svc.SeedMock(u)
	if err != nil {
		mapServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{"createdOrRefreshed": pages})
}

func (s *Server) getPage(w http.ResponseWriter, r *http.Request) {
	u, ok := requireUser(w, r)
	if !ok {
		return
	}
	view, err := s.svc.GetPage(u, r.PathValue("id"))
	if err != nil {
		mapServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) rerun(w http.ResponseWriter, r *http.Request) {
	u, ok := requireUser(w, r)
	if !ok {
		return
	}
	page, err := s.svc.Rerun(u, r.PathValue("id"))
	if err != nil {
		mapServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) pending(w http.ResponseWriter, r *http.Request) {
	u, ok := requireUser(w, r)
	if !ok {
		return
	}
	words, err := s.svc.PendingWords(u, r.PathValue("id"))
	if err != nil {
		mapServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, words)
}

func (s *Server) advance(w http.ResponseWriter, r *http.Request) {
	u, ok := requireUser(w, r)
	if !ok {
		return
	}
	page, err := s.svc.AdvanceStage(u, r.PathValue("id"))
	if err != nil {
		mapServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) addManual(w http.ResponseWriter, r *http.Request) {
	u, ok := requireUser(w, r)
	if !ok {
		return
	}
	var req manualRequest
	if err := decodeBody(r, &req); err != nil || req.Value == "" {
		writeError(w, http.StatusBadRequest, "value is required")
		return
	}
	mw, err := s.svc.AddManualWord(u, r.PathValue("id"), req.Value, req.BBox)
	if err != nil {
		mapServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, mw)
}

func (s *Server) confirm(w http.ResponseWriter, r *http.Request) {
	u, ok := requireUser(w, r)
	if !ok {
		return
	}
	var req confirmRequest
	if err := decodeBody(r, &req); err != nil || req.Candidate == "" {
		writeError(w, http.StatusBadRequest, "candidate is required")
		return
	}
	word, err := s.svc.ConfirmWord(u, r.PathValue("id"), req.Candidate)
	if err != nil {
		mapServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, word)
}

func (s *Server) annotate(w http.ResponseWriter, r *http.Request) {
	u, ok := requireUser(w, r)
	if !ok {
		return
	}
	var req annotateRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	word, err := s.svc.Annotate(u, r.PathValue("id"), req.Annotation)
	if err != nil {
		mapServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, word)
}

func (s *Server) failures(w http.ResponseWriter, r *http.Request) {
	u, ok := requireUser(w, r)
	if !ok {
		return
	}
	items, err := s.svc.Failures(u)
	if err != nil {
		mapServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleFailure(w http.ResponseWriter, r *http.Request) {
	u, ok := requireUser(w, r)
	if !ok {
		return
	}
	var req failureRequest
	if err := decodeBody(r, &req); err != nil || req.Status == "" {
		writeError(w, http.StatusBadRequest, "status is required")
		return
	}
	f, err := s.svc.HandleFailure(u, r.PathValue("id"), req.Status)
	if err != nil {
		mapServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (s *Server) audit(w http.ResponseWriter, r *http.Request) {
	u, ok := requireUser(w, r)
	if !ok {
		return
	}
	events, err := s.svc.AuditEvents(u)
	if err != nil {
		mapServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, events)
}
