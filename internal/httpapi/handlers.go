package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/lsafjasf/20261207/internal/engine"
	"github.com/lsafjasf/20261207/internal/model"
	"github.com/lsafjasf/20261207/internal/store"
)

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "time": time.Now().UTC()})
}

func (s *Server) handleIndex(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service": "preference-correction-impact",
		"go":      "standard library only",
		"routes": []string{
			"POST /api/scenario/seed", "POST /api/preferences/correct",
			"GET /api/graph", "GET /api/objects", "GET /api/objects/{id}",
			"GET /api/queue", "POST /api/queue/retry", "POST /api/queue/retry-all",
			"GET /api/corrections", "GET /api/locks", "POST /api/locks",
			"POST /api/locks/{id}/release", "POST /api/locks/{id}/renew",
			"GET /api/rollbacks", "POST /api/rollbacks/{id}/execute",
			"GET /api/history", "GET /api/reports", "POST /api/mock/faults",
		},
	})
}

func (s *Server) handleGraph(w http.ResponseWriter, _ *http.Request) {
	_ = s.eng.Store().View(func(st *store.State) error {
		writeJSON(w, http.StatusOK, st.Graph)
		return nil
	})
}

func (s *Server) handleObjects(w http.ResponseWriter, _ *http.Request) {
	_ = s.eng.Store().View(func(st *store.State) error {
		objects := make([]*model.Object, 0, len(st.Objects))
		for _, obj := range st.Objects {
			objects = append(objects, obj)
		}
		writeJSON(w, http.StatusOK, objects)
		return nil
	})
}

func (s *Server) handleObject(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var obj *model.Object
	_ = s.eng.Store().View(func(st *store.State) error {
		obj = st.Objects[id]
		return nil
	})
	if obj == nil {
		writeError(w, engine.ErrNotFound)
		return
	}
	writeJSON(w, http.StatusOK, obj)
}

func (s *Server) handlePreferences(w http.ResponseWriter, _ *http.Request) {
	_ = s.eng.Store().View(func(st *store.State) error {
		prefs := make([]*model.Preference, 0, len(st.Preferences))
		for _, p := range st.Preferences {
			prefs = append(prefs, p)
		}
		writeJSON(w, http.StatusOK, prefs)
		return nil
	})
}

func (s *Server) handleSeed(w http.ResponseWriter, _ *http.Request) {
	result, err := s.eng.SeedMockScenario()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleCorrect(w http.ResponseWriter, r *http.Request) {
	var req engine.CorrectRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}
	report, err := s.eng.CorrectPreference(req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleQueue(w http.ResponseWriter, r *http.Request) {
	onlyOpen := r.URL.Query().Get("status") == "open"
	_ = s.eng.Store().View(func(st *store.State) error {
		items := make([]model.PendingItem, 0, len(st.Pending))
		for _, it := range st.Pending {
			if onlyOpen && it.Status != model.PendingStatusOpen {
				continue
			}
			items = append(items, it)
		}
		writeJSON(w, http.StatusOK, items)
		return nil
	})
}

type retryRequest struct {
	ID       string `json:"id"`
	ObjectID string `json:"object_id"`
}

func (s *Server) handleRetryOne(w http.ResponseWriter, r *http.Request) {
	var req retryRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	key := req.ID
	if key == "" {
		key = req.ObjectID
	}
	if key == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id or object_id required"})
		return
	}
	result, err := s.eng.RetryPending(key)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleRetryAll(w http.ResponseWriter, _ *http.Request) {
	results, err := s.eng.RetryAllPending()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, results)
}

func (s *Server) handleCorrections(w http.ResponseWriter, _ *http.Request) {
	_ = s.eng.Store().View(func(st *store.State) error {
		writeJSON(w, http.StatusOK, st.Corrections)
		return nil
	})
}

func (s *Server) handleLocks(w http.ResponseWriter, _ *http.Request) {
	_ = s.eng.Store().View(func(st *store.State) error {
		writeJSON(w, http.StatusOK, st.Locks)
		return nil
	})
}

func (s *Server) handleAcquireLock(w http.ResponseWriter, r *http.Request) {
	var req engine.AcquireLockRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}
	lock, err := s.eng.AcquireLock(req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, lock)
}

func (s *Server) handleReleaseLock(w http.ResponseWriter, r *http.Request) {
	lock, err := s.eng.ReleaseLock(r.PathValue("id"), "http-api")
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, lock)
}

func (s *Server) handleRenewLock(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TTLSeconds int `json:"ttl_seconds"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	lock, err := s.eng.RenewLock(r.PathValue("id"), body.TTLSeconds)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, lock)
}

func (s *Server) handleRollbacks(w http.ResponseWriter, _ *http.Request) {
	_ = s.eng.Store().View(func(st *store.State) error {
		writeJSON(w, http.StatusOK, st.Rollbacks)
		return nil
	})
}

func (s *Server) handleRollback(w http.ResponseWriter, r *http.Request) {
	result, err := s.eng.Rollback(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleHistory(w http.ResponseWriter, _ *http.Request) {
	_ = s.eng.Store().View(func(st *store.State) error {
		writeJSON(w, http.StatusOK, st.History)
		return nil
	})
}

func (s *Server) handleReports(w http.ResponseWriter, _ *http.Request) {
	_ = s.eng.Store().View(func(st *store.State) error {
		writeJSON(w, http.StatusOK, st.Reports)
		return nil
	})
}

type faultRequest struct {
	ObjectID string `json:"object_id"`
	Fault    bool   `json:"fault"`
	Message  string `json:"message"`
}

func (s *Server) handleMockFault(w http.ResponseWriter, r *http.Request) {
	var req faultRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}
	if req.ObjectID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "object_id required"})
		return
	}
	s.eng.SetMockFault(req.ObjectID, req.Fault, req.Message)
	writeJSON(w, http.StatusOK, map[string]any{
		"object_id": req.ObjectID, "fault_injected": req.Fault, "at": time.Now().UTC(),
	})
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, engine.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, engine.ErrConflict):
		status = http.StatusConflict
	case errors.Is(err, engine.ErrInvalid):
		status = http.StatusBadRequest
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
