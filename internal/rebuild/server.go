package rebuild

import (
	"encoding/json"
	"net/http"
	"strconv"
)

// Server exposes the rebuild workflow over HTTP (stdlib only).
type Server struct {
	store *Store
	mock  *MockSource
	gate  *WriteGate
	mux   *http.ServeMux
}

func NewServer(store *Store) *Server {
	s := &Server{store: store, mock: NewMockSource(), gate: NewWriteGate(), mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /manifest", s.handleManifest)
	s.mux.HandleFunc("POST /rebuild", s.handleRebuild)
	s.mux.HandleFunc("GET /batches", s.handleBatches)
	s.mux.HandleFunc("GET /index", s.handleIndex)
	s.mux.HandleFunc("POST /sessions", s.handleCreateSession)
	s.mux.HandleFunc("POST /migrate", s.handleMigrate)
	s.mux.HandleFunc("GET /gate", s.handleGate)
	return s
}

func (s *Server) Handler() http.Handler { return s.mux }

func writeJSONResponse(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// handleManifest builds the rebuild manifest and returns the query
// output: every missing item and affected session, each attributed
// to its source (store or local mock replay).
func (s *Server) handleManifest(w http.ResponseWriter, r *http.Request) {
	m, err := BuildManifest(s.store, s.mock.Replay()...)
	if err != nil {
		writeJSONResponse(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSONResponse(w, http.StatusOK, map[string]any{
		"manifest":           m,
		"incomplete_branches": s.mock.IncompleteBranches(),
	})
}

func (s *Server) handleRebuild(w http.ResponseWriter, r *http.Request) {
	batchSize, _ := strconv.Atoi(r.URL.Query().Get("batch_size"))
	m, err := BuildManifest(s.store, s.mock.Replay()...)
	if err != nil {
		writeJSONResponse(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	res, err := Rebuild(s.store, m, batchSize)
	if err != nil {
		writeJSONResponse(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if !res.OK {
		// Rebuild failed: keep serving the old index and close the
		// write gate so the new structure cannot receive writes.
		s.gate.Close("rebuild failed: " + res.Failure)
	}
	writeJSONResponse(w, http.StatusOK, res)
}

func (s *Server) handleBatches(w http.ResponseWriter, r *http.Request) {
	files, err := s.store.BatchRecords()
	if err != nil {
		writeJSONResponse(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	records := make([]BatchRecord, 0, len(files))
	for _, f := range files {
		var rec BatchRecord
		if err := readJSON(f, &rec); err == nil && rec.Batch > 0 {
			records = append(records, rec)
		}
	}
	writeJSONResponse(w, http.StatusOK, map[string]any{"files": files, "records": records})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	idx, err := LoadIndex(s.store)
	if err != nil {
		writeJSONResponse(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSONResponse(w, http.StatusOK, idx)
}

// handleCreateSession ingests a session. Writes that target the
// new index structure are refused while the gate is closed.
func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID          string      `json:"id"`
		Data        SessionData `json:"data"`
		NewStructure bool       `json:"new_structure"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONResponse(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if body.ID == "" {
		writeJSONResponse(w, http.StatusBadRequest, map[string]string{"error": "id is required"})
		return
	}
	if body.NewStructure {
		if err := s.gate.AllowWrite(); err != nil {
			writeJSONResponse(w, http.StatusForbidden, map[string]string{"error": err.Error()})
			return
		}
	}
	if err := s.store.SaveSession(body.ID, &body.Data); err != nil {
		writeJSONResponse(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSONResponse(w, http.StatusCreated, map[string]string{"status": "saved", "id": body.ID})
}

// handleMigrate runs the schema migration. Permission and source
// are verified first; any failure keeps the write gate closed.
func (s *Server) handleMigrate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Role  string `json:"role"`
		Fail  bool   `json:"simulate_failure"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONResponse(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	src := Source{Kind: "store", Name: s.store.dir}
	err := s.gate.Migrate(body.Role, src, func() error {
		if body.Fail {
			return errSimulatedMigration
		}
		return nil
	})
	if err != nil {
		writeJSONResponse(w, http.StatusConflict, map[string]any{
			"error": err.Error(), "gate_open": s.gate.Open(), "audit": s.gate.Audit(),
		})
		return
	}
	writeJSONResponse(w, http.StatusOK, map[string]any{"gate_open": s.gate.Open(), "audit": s.gate.Audit()})
}

var errSimulatedMigration = &migrationError{"simulated migration failure"}

type migrationError struct{ msg string }

func (e *migrationError) Error() string { return e.msg }

func (s *Server) handleGate(w http.ResponseWriter, r *http.Request) {
	writeJSONResponse(w, http.StatusOK, map[string]any{
		"open":  s.gate.Open(),
		"audit": s.gate.Audit(),
	})
}
