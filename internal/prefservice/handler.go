package prefservice

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"prefservice/internal/taskflow"
)

// Handler builds the standard-library HTTP mux for the service.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("POST /preferences", s.handleApply)
	mux.HandleFunc("GET /preferences/{userId}", s.handleResolve)
	mux.HandleFunc("GET /preferences/{userId}/localized", s.handleLocalized)
	mux.HandleFunc("POST /tasks", s.handleCreateTask)
	mux.HandleFunc("GET /tasks", s.handleListTasks)
	mux.HandleFunc("GET /tasks/{id}", s.handleGetTask)
	mux.HandleFunc("POST /tasks/{id}/advance", s.handleAdvanceTask)
	mux.HandleFunc("POST /tasks/{id}/lock", s.handleLockTask)
	mux.HandleFunc("POST /tasks/{id}/unlock", s.handleUnlockTask)
	mux.HandleFunc("GET /regions", s.handleRegions)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func (s *Service) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"run":     s.Manager.Run(),
		"version": s.Manager.Version(),
	})
}

func (s *Service) handleApply(w http.ResponseWriter, r *http.Request) {
	var in Preference
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if in.UserID == "" || in.Kind == "" || in.Value == "" {
		writeError(w, http.StatusBadRequest, errors.New("userId, kind and value are required"))
		return
	}
	outcome, err := s.Manager.Apply(in)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	status := http.StatusCreated
	if !outcome.Applied {
		status = http.StatusConflict
	}
	writeJSON(w, status, outcome)
}

func (s *Service) handleResolve(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("userId")
	kinds := []Kind{KindLanguage, KindTimezone, KindSalutation}
	result := map[Kind]Resolution{}
	allConflicts := []Conflict{}
	for _, kind := range kinds {
		resolution, conflicts := s.Manager.ResolveUser(userID, kind)
		result[kind] = resolution
		allConflicts = append(allConflicts, conflicts...)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"userId":      userID,
		"resolutions": result,
		"conflicts":   allConflicts,
		"run":         s.Manager.Run(),
		"version":     s.Manager.Version(),
	})
}

func (s *Service) handleLocalized(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("userId")
	resolutions := map[Kind]Resolution{}
	for _, kind := range []Kind{KindLanguage, KindTimezone, KindSalutation} {
		resolution, _ := s.Manager.ResolveUser(userID, kind)
		resolutions[kind] = resolution
	}
	regionHint := r.URL.Query().Get("region")
	writeJSON(w, http.StatusOK, s.Localize(userID, regionHint, resolutions))
}

type createTaskRequest struct {
	ID string `json:"id"`
}

func (s *Service) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	var req createTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	req.ID = strings.TrimSpace(req.ID)
	if req.ID == "" {
		writeError(w, http.StatusBadRequest, errors.New("task id is required"))
		return
	}
	snapshot := s.Tasks.Create(req.ID, s.Manager.Run(), s.Manager.Version())
	writeJSON(w, http.StatusCreated, snapshot)
}

func (s *Service) handleListTasks(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.Tasks.List())
}

func (s *Service) handleGetTask(w http.ResponseWriter, r *http.Request) {
	snapshot, ok := s.Tasks.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, ErrUnknownTask)
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

type advanceRequest struct {
	State taskflow.State `json:"state"`
}

func (s *Service) handleAdvanceTask(w http.ResponseWriter, r *http.Request) {
	var req advanceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	snapshot, err := s.Tasks.Advance(r.PathValue("id"), req.State)
	switch {
	case errors.Is(err, ErrUnknownTask):
		writeError(w, http.StatusNotFound, err)
	case errors.Is(err, taskflow.ErrIllegalTransition):
		writeError(w, http.StatusConflict, err)
	case errors.Is(err, taskflow.ErrLocked):
		writeError(w, http.StatusLocked, err)
	case err != nil:
		writeError(w, http.StatusInternalServerError, err)
	default:
		writeJSON(w, http.StatusOK, snapshot)
	}
}

func (s *Service) handleLockTask(w http.ResponseWriter, r *http.Request) {
	snapshot, err := s.Tasks.Lock(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

func (s *Service) handleUnlockTask(w http.ResponseWriter, r *http.Request) {
	snapshot, err := s.Tasks.Unlock(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

func (s *Service) handleRegions(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"regions": s.Regions.Regions()})
}
