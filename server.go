package main

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"time"
)

//go:embed web
var webFS embed.FS

// Server wires the store to the browser-facing JSON API.
type Server struct {
	store *Store
	now   func() time.Time
}

// NewServer builds the HTTP handler tree.
func NewServer(store *Store) http.Handler {
	srv := &Server{store: store, now: func() time.Time { return time.Now().UTC() }}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", srv.health)
	mux.HandleFunc("GET /api/mockdata", srv.listMock)
	mux.HandleFunc("POST /api/mockdata/{id}/replay", srv.replay)

	mux.HandleFunc("POST /api/snapshots/lock", srv.lock)
	mux.HandleFunc("POST /api/snapshots/refresh", srv.refresh)
	mux.HandleFunc("GET /api/snapshots", srv.listSnapshots)
	mux.HandleFunc("GET /api/snapshots/{id}", srv.getSnapshot)

	mux.HandleFunc("POST /api/snapshots/{id}/candidates", srv.createCandidateHandler)
	mux.HandleFunc("GET /api/candidates", srv.listCandidates)
	mux.HandleFunc("POST /api/candidates/{id}/validate", srv.validate)
	mux.HandleFunc("POST /api/candidates/{id}/deliver", srv.deliver)

	mux.HandleFunc("GET /api/conflicts", srv.listConflicts)
	mux.HandleFunc("POST /api/conflicts/{id}/confirm", srv.confirm)

	mux.HandleFunc("GET /api/replays", srv.listReplays)

	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /", http.FileServer(http.FS(sub)))

	return logging(mux)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 4<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) listMock(w http.ResponseWriter, r *http.Request) {
	scenarios, err := loadMockScenarios()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	out := make([]mockSummary, 0, len(scenarios))
	for _, sc := range scenarios {
		out = append(out, mockSummary{
			ID: sc.ID, Title: sc.Title, QueryID: sc.QueryID, CandidateCount: len(sc.Candidates),
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) replay(w http.ResponseWriter, r *http.Request) {
	req := struct {
		Caller string `json:"caller"`
	}{Caller: "browser"}
	if r.ContentLength != 0 {
		if err := decode(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	summary, err := s.store.replayScenario(r.PathValue("id"), req.Caller, s.now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, summary)
}

func (s *Server) lock(w http.ResponseWriter, r *http.Request) {
	var req lockRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.store.mu.Lock()
	snap, reused, err := s.store.lockSnapshot(req, s.now())
	if err == nil {
		err = s.store.persist()
	}
	view := s.store.viewLocked(snap)
	s.store.mu.Unlock()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	status := http.StatusCreated
	if reused {
		status = http.StatusOK
	}
	writeJSON(w, status, view)
}

func (s *Server) refresh(w http.ResponseWriter, r *http.Request) {
	var req lockRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	report, err := s.store.refreshSnapshot(req, s.now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) listSnapshots(w http.ResponseWriter, r *http.Request) {
	s.store.mu.RLock()
	defer s.store.mu.RUnlock()
	writeJSON(w, http.StatusOK, s.store.state.Snapshots)
}

func (s *Server) getSnapshot(w http.ResponseWriter, r *http.Request) {
	s.store.mu.RLock()
	defer s.store.mu.RUnlock()
	snap := s.store.snapshotByID(r.PathValue("id"))
	if snap == nil {
		writeError(w, http.StatusNotFound, errors.New("snapshot not found"))
		return
	}
	writeJSON(w, http.StatusOK, s.store.viewLocked(snap))
}

func (s *Server) createCandidateHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Caller string      `json:"caller"`
		Source string      `json:"source"`
		Config ChartConfig `json:"config"`
	}
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	snap := s.store.snapshotByID(r.PathValue("id"))
	if snap == nil {
		writeError(w, http.StatusNotFound, errors.New("snapshot not found"))
		return
	}
	cand, conflicts, err := s.store.createCandidate(snap, req.Config,
		nonEmpty(req.Source, "manual"), nonEmpty(req.Caller, "browser"), true, s.now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.persist(); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"candidate": cand, "conflicts": conflicts})
}

func (s *Server) listCandidates(w http.ResponseWriter, r *http.Request) {
	s.store.mu.RLock()
	defer s.store.mu.RUnlock()
	writeJSON(w, http.StatusOK, s.store.state.Candidates)
}

func (s *Server) validate(w http.ResponseWriter, r *http.Request) {
	report, err := s.store.validateCandidate(r.PathValue("id"), s.now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) deliver(w http.ResponseWriter, r *http.Request) {
	req := struct {
		Caller string `json:"caller"`
	}{Caller: "browser"}
	if r.ContentLength != 0 {
		if err := decode(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	delivery, err := s.store.deliverCandidate(r.PathValue("id"), req.Caller, s.now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, delivery)
}

func (s *Server) listConflicts(w http.ResponseWriter, r *http.Request) {
	s.store.mu.RLock()
	defer s.store.mu.RUnlock()
	conflicts := s.store.state.Conflicts
	if snapshotID := r.URL.Query().Get("snapshotId"); snapshotID != "" {
		filtered := make([]*Conflict, 0)
		for _, c := range conflicts {
			if c.SnapshotID == snapshotID {
				filtered = append(filtered, c)
			}
		}
		conflicts = filtered
	}
	writeJSON(w, http.StatusOK, conflicts)
}

func (s *Server) confirm(w http.ResponseWriter, r *http.Request) {
	var req confirmRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	c, err := s.store.confirmConflict(r.PathValue("id"), req, s.now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) listReplays(w http.ResponseWriter, r *http.Request) {
	s.store.mu.RLock()
	defer s.store.mu.RUnlock()
	writeJSON(w, http.StatusOK, s.store.state.Replays)
}
