package httpapi

import (
	"net/http"
	"strconv"

	"reviewbatch/internal/mock"
)

type mockCommitReq struct {
	SHA        string   `json:"sha"`
	Title      string   `json:"title"`
	ParentSHAs []string `json:"parent_shas"`
	Files      []string `json:"files"`
	Interface  string   `json:"interface"`
	Version    string   `json:"version"`
}

func (s *Server) addMockCommit(w http.ResponseWriter, r *http.Request) {
	var req mockCommitReq
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	err := s.svc.Mock().Add(mock.MockCommit{
		SHA:        req.SHA,
		Title:      req.Title,
		ParentSHAs: req.ParentSHAs,
		Files:      req.Files,
		Interface:  req.Interface,
		Version:    req.Version,
	})
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"sha": req.SHA})
}

type rebaseMockReq struct {
	NewSHA       string `json:"new_sha"`
	NewParentSHA string `json:"new_parent_sha"`
}

func (s *Server) rebaseMock(w http.ResponseWriter, r *http.Request) {
	var req rebaseMockReq
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	newSHA, mc, err := s.svc.Mock().Rebase(r.PathValue("sha"), req.NewParentSHA)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"sha": newSHA, "commit": mc})
}

type registerReq struct {
	SHA    string `json:"sha"`
	Source string `json:"source"`
}

func (s *Server) registerCommit(w http.ResponseWriter, r *http.Request) {
	var req registerReq
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	node, err := s.svc.Register(req.SHA, defaultSource(req.Source))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusCreated, node)
}

func (s *Server) listCommits(w http.ResponseWriter, _ *http.Request) {
	state := s.svc.State()
	out := make([]any, 0, len(state.Commits))
	for _, node := range state.Commits {
		out = append(out, node)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getCommit(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r, "id")
	if !ok {
		return
	}
	node, exists := s.svc.State().Commits[id]
	if !exists {
		writeError(w, http.StatusNotFound, errMissing("commit", id))
		return
	}
	writeJSON(w, http.StatusOK, node)
}

type sourceReq struct {
	Source string `json:"source"`
}

func (s *Server) withdrawCommit(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r, "id")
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
	if err := s.svc.Withdraw(id, defaultSource(req.Source)); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, s.svc.State().Commits[id])
}

type rebaseCommitReq struct {
	NewSHA       string `json:"new_sha"`
	NewParentSHA string `json:"new_parent_sha"`
	Source       string `json:"source"`
}

func (s *Server) rebaseCommit(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r, "id")
	if !ok {
		return
	}
	var req rebaseCommitReq
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	node, err := s.svc.Rebase(id, req.NewSHA, req.NewParentSHA, defaultSource(req.Source))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusCreated, node)
}

func (s *Server) requeueCommit(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r, "id")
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
	if err := s.svc.Requeue(id, defaultSource(req.Source)); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, s.svc.State().Commits[id])
}

func parseID(w http.ResponseWriter, r *http.Request, key string) (int, bool) {
	id, err := strconv.Atoi(r.PathValue(key))
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, errMissing(key, r.PathValue(key)))
		return 0, false
	}
	return id, true
}

func defaultSource(source string) string {
	if source == "" {
		return "http-api"
	}
	return source
}

type notFoundErr struct{ label string }

func (e *notFoundErr) Error() string { return e.label }

func errMissing(kind string, id any) error {
	return &notFoundErr{label: kind + " " + strconv.Quote(toString(id)) + " not found"}
}

func toString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return strconv.Itoa(v.(int))
}
