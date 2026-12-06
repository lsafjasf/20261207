// Package service wires the store, masker, secure logger and audit recorder
// into an HTTP service whose every response is traceable to an authorization
// level and whose raw sensitive values never reach a log or debug surface.
package service

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"memshield/internal/audit"
	"memshield/internal/correl"
	"memshield/internal/logx"
	"memshield/internal/mask"
	"memshield/internal/memory"
)

// Config holds the runtime dependencies of the service.
type Config struct {
	Store        *memory.Store
	Masker       *mask.Masker
	Directory    *mask.Directory
	SecureLog    *logx.Logger
	Audit        *audit.Recorder
	ServerSecret []byte
	Logger       *slog.Logger
	Now          func() time.Time
}

// Server is the HTTP service.
type Server struct {
	cfg Config
	mux *http.ServeMux
}

// New constructs the server and registers its routes.
func New(cfg Config) *Server {
	s := &Server{cfg: cfg, mux: http.NewServeMux()}
	s.routes()
	return s
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("POST /v1/memories", s.handleCreate)
	s.mux.HandleFunc("GET /v1/memories/{id}", s.handleQuery)
	s.mux.HandleFunc("GET /v1/debug/memories/{id}", s.handleDebug)
	s.mux.HandleFunc("PUT /v1/memories/{id}", s.handleUpdate)
	s.mux.HandleFunc("DELETE /v1/memories/{id}", s.handleDelete)
	s.mux.HandleFunc("GET /v1/audit/usage", s.handleUsage)
	s.mux.HandleFunc("GET /v1/audit/failures", s.handleFailures)
	s.mux.HandleFunc("GET /v1/debug/log", s.handleLog)
	s.mux.HandleFunc("POST /v1/mock/sensitive-logs", s.handleMockSensitive)
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
}

// envelope is the common traceable response wrapper.
type envelope struct {
	Caller string `json:"caller"`
	Level  string `json:"level"`
	Status string `json:"status"`
	Data   any    `json:"data,omitempty"`
	Error  string `json:"error,omitempty"`
}

func (s *Server) caller(r *http.Request) mask.Caller {
	return s.cfg.Directory.Resolve(r.Header.Get("X-Caller"))
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, status int, message string) {
	writeJSON(w, status, envelope{
		Caller: s.caller(r).ID,
		Level:  s.caller(r).Level.String(),
		Status: "error",
		Error:  message,
	})
}

// refHash computes the irreversible correlation hash for a memory.
func (s *Server) refHash(mem memory.Memory) string {
	return correl.Hash(s.cfg.ServerSecret, mem.CorrelKey, "memory:"+mem.ID)
}

// valueHash computes an irreversible hash of an individual field value so a
// failed-masking record stays traceable without storing the raw value.
func (s *Server) valueHash(mem memory.Memory, fieldName, value string) string {
	return correl.Hash(s.cfg.ServerSecret, mem.CorrelKey, "value:"+fieldName+":"+value)
}

type fieldInput struct {
	Name  string    `json:"name"`
	Kind  mask.Kind `json:"kind"`
	Value string    `json:"value"`
}

type createRequest struct {
	Fields []fieldInput `json:"fields"`
}

func decodeBody(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func toFields(in []fieldInput) []mask.Field {
	out := make([]mask.Field, 0, len(in))
	for _, f := range in {
		kind := f.Kind
		if kind == "" || kind == mask.KindUnknown {
			kind = mask.InferKind(f.Name)
		}
		out = append(out, mask.Field{Name: f.Name, Kind: kind, Value: f.Value})
	}
	return out
}

func (s *Server) handleCreate(w http.ResponseWriter, r *http.Request) {
	caller := s.caller(r)
	var req createRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.fail(w, r, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if len(req.Fields) == 0 {
		s.fail(w, r, http.StatusBadRequest, "at least one field is required")
		return
	}

	fields := toFields(req.Fields)
	views, failures := s.cfg.Masker.MaskFields(fields, caller.Level)

	key, err := correl.NewMemoryKey()
	if err != nil {
		s.fail(w, r, http.StatusInternalServerError, "key generation failed")
		return
	}
	id, version, err := s.cfg.Store.Create(fields, key)
	if err != nil {
		s.fail(w, r, http.StatusInternalServerError, "storage failure")
		return
	}
	mem, _ := s.cfg.Store.Get(id)
	ref := s.refHash(mem)

	for _, f := range fields {
		for _, fail := range failures {
			if fail.Field == f.Name {
				s.cfg.Audit.Failure(caller, ref, version, fail, s.valueHash(mem, f.Name, f.Value))
			}
		}
	}

	status := "ok"
	if len(failures) > 0 {
		status = "masking_failed"
	}
	_ = s.cfg.SecureLog.Record(caller, "create", ref, version, status, views, failures)
	s.cfg.Audit.Usage(caller, "create", ref, version, status)
	s.cfg.Logger.Info("memory created", "caller", caller.ID, "level", caller.Level.String(),
		"status", status, "fields", len(fields), "failures", len(failures))

	writeJSON(w, http.StatusCreated, envelope{
		Caller: caller.ID,
		Level:  caller.Level.String(),
		Status: status,
		Data: map[string]any{
			"memory_id":  id,
			"memory_ref": ref,
			"version":    version,
			"fields":     views,
			"failures":   failures,
		},
	})
}

func (s *Server) handleUpdate(w http.ResponseWriter, r *http.Request) {
	caller := s.caller(r)
	id := r.PathValue("id")
	mem, err := s.cfg.Store.Get(id)
	if errors.Is(err, memory.ErrNotFound) {
		s.fail(w, r, http.StatusNotFound, "memory not found")
		return
	}

	var req createRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.fail(w, r, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if len(req.Fields) == 0 {
		s.fail(w, r, http.StatusBadRequest, "at least one field is required")
		return
	}

	fields := toFields(req.Fields)
	views, failures := s.cfg.Masker.MaskFields(fields, caller.Level)
	version, err := s.cfg.Store.Update(id, fields)
	if err != nil {
		s.fail(w, r, http.StatusInternalServerError, "storage failure")
		return
	}
	mem, _ = s.cfg.Store.Get(id)
	ref := s.refHash(mem)

	for _, f := range fields {
		for _, fail := range failures {
			if fail.Field == f.Name {
				s.cfg.Audit.Failure(caller, ref, version, fail, s.valueHash(mem, f.Name, f.Value))
			}
		}
	}
	status := "ok"
	if len(failures) > 0 {
		status = "masking_failed"
	}
	_ = s.cfg.SecureLog.Record(caller, "update", ref, version, status, views, failures)
	s.cfg.Audit.Usage(caller, "update", ref, version, status)

	writeJSON(w, http.StatusOK, envelope{
		Caller: caller.ID,
		Level:  caller.Level.String(),
		Status: status,
		Data: map[string]any{
			"memory_id":  id,
			"memory_ref": ref,
			"version":    version,
			"fields":     views,
			"failures":   failures,
		},
	})
}
