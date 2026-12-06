// Package server exposes the VQA service over HTTP using only the
// standard library.
package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"vqasvc/internal/archive"
	"vqasvc/internal/region"
	"vqasvc/internal/scene"
	"vqasvc/internal/task"
)

// Server wires HTTP handlers to the domain services.
type Server struct {
	scenes  *scene.Store
	regions *region.Registry
	tasks   *task.Manager
	archive *archive.Archive
	mux     *http.ServeMux
}

// New builds the server and registers routes.
func New(scenes *scene.Store, regions *region.Registry, tasks *task.Manager, arc *archive.Archive) *Server {
	s := &Server{scenes: scenes, regions: regions, tasks: tasks, archive: arc, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /api/scenes", s.listScenes)
	s.mux.HandleFunc("GET /api/scenes/{id}", s.getScene)
	s.mux.HandleFunc("GET /api/scenes/{id}/hover", s.hover)
	s.mux.HandleFunc("POST /api/scenes/{id}/objects/{objID}/move", s.moveObject)
	s.mux.HandleFunc("POST /api/tasks", s.createTask)
	s.mux.HandleFunc("GET /api/tasks", s.listTasks)
	s.mux.HandleFunc("GET /api/tasks/{id}", s.getTask)
	s.mux.HandleFunc("POST /api/tasks/{id}/reject", s.rejectTask)
	s.mux.HandleFunc("POST /api/tasks/{id}/regenerate", s.regenerateTask)
	s.mux.HandleFunc("GET /api/regions/{id}", s.getRegion)
	s.mux.HandleFunc("GET /api/archive/{name}", s.getArchive)
	return s
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler { return s.mux }

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return false
	}
	return true
}

func (s *Server) listScenes(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.scenes.List())
}

func (s *Server) getScene(w http.ResponseWriter, r *http.Request) {
	sc, err := s.scenes.Get(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, sc)
}

func (s *Server) hover(w http.ResponseWriter, r *http.Request) {
	x, errX := strconv.Atoi(r.URL.Query().Get("x"))
	y, errY := strconv.Atoi(r.URL.Query().Get("y"))
	if errX != nil || errY != nil {
		writeErr(w, http.StatusBadRequest, errors.New("x and y must be integers"))
		return
	}
	hit, err := s.scenes.Hover(r.PathValue("id"), x, y)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, hit)
}

func (s *Server) moveObject(w http.ResponseWriter, r *http.Request) {
	var body struct {
		X int `json:"x"`
		Y int `json:"y"`
	}
	if !decode(w, r, &body) {
		return
	}
	obj, err := s.scenes.MoveObject(r.PathValue("id"), r.PathValue("objID"), body.X, body.Y)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, obj)
}

func (s *Server) createTask(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SceneID  string `json:"scene_id"`
		Question string `json:"question"`
		Caller   string `json:"caller"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.SceneID == "" || body.Question == "" {
		writeErr(w, http.StatusBadRequest, errors.New("scene_id and question are required"))
		return
	}
	t, err := s.tasks.Create(body.SceneID, body.Question, body.Caller)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) listTasks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.tasks.List())
}

func (s *Server) getTask(w http.ResponseWriter, r *http.Request) {
	t, err := s.tasks.Get(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) rejectTask(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Reviewer string `json:"reviewer"`
		Reason   string `json:"reason"`
	}
	if !decode(w, r, &body) {
		return
	}
	t, err := s.tasks.Reject(r.PathValue("id"), body.Reviewer, body.Reason)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) regenerateTask(w http.ResponseWriter, r *http.Request) {
	t, err := s.tasks.Regenerate(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) getRegion(w http.ResponseWriter, r *http.Request) {
	reg, ok := s.regions.Get(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, errors.New("region not found"))
		return
	}
	writeJSON(w, http.StatusOK, reg)
}

func (s *Server) getArchive(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name != archive.RejectionsFile && name != archive.StaleRefsFile {
		writeErr(w, http.StatusNotFound, errors.New("unknown archive"))
		return
	}
	records, err := s.archive.Read(name)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if records == nil {
		_, _ = w.Write([]byte("[]"))
		return
	}
	out, _ := json.Marshal(records)
	_, _ = w.Write(out)
}
