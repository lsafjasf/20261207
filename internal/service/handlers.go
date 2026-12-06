package service

import (
	"errors"
	"net/http"

	"memshield/internal/correl"
	"memshield/internal/memory"
)

func (s *Server) handleQuery(w http.ResponseWriter, r *http.Request) {
	s.queryMemory(w, r, false)
}

func (s *Server) handleDebug(w http.ResponseWriter, r *http.Request) {
	s.queryMemory(w, r, true)
}

func (s *Server) queryMemory(w http.ResponseWriter, r *http.Request, debug bool) {
	caller := s.caller(r)
	id := r.PathValue("id")
	mem, err := s.cfg.Store.Get(id)
	if errors.Is(err, memory.ErrNotFound) {
		s.cfg.Audit.Usage(caller, action(debug), "", 0, "not_found")
		s.fail(w, r, http.StatusNotFound, "memory not found")
		return
	}

	views, failures := s.cfg.Masker.MaskFields(mem.Fields, caller.Level)
	ref := s.refHash(mem)

	for _, f := range mem.Fields {
		for _, fail := range failures {
			if fail.Field == f.Name {
				s.cfg.Audit.Failure(caller, ref, mem.Version, fail, s.valueHash(mem, f.Name, f.Value))
			}
		}
	}

	status := "ok"
	if len(failures) > 0 {
		status = "masking_failed"
	}
	act := action(debug)
	_ = s.cfg.SecureLog.Record(caller, act, ref, mem.Version, status, views, failures)
	s.cfg.Audit.Usage(caller, act, ref, mem.Version, status)

	data := map[string]any{
		"memory_id":  mem.ID,
		"memory_ref": ref,
		"version":    mem.Version,
		"fields":     views,
		"failures":   failures,
		"debug":      debug,
	}
	writeJSON(w, http.StatusOK, envelope{
		Caller: caller.ID,
		Level:  caller.Level.String(),
		Status: status,
		Data:   data,
	})
}

func action(debug bool) string {
	if debug {
		return "debug_query"
	}
	return "query"
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	caller := s.caller(r)
	id := r.PathValue("id")
	mem, err := s.cfg.Store.Get(id)
	if errors.Is(err, memory.ErrNotFound) {
		s.fail(w, r, http.StatusNotFound, "memory not found")
		return
	}
	ref := s.refHash(mem)

	// Audit before wiping the key so the delete event can carry the same
	// irreversible hash the prior records use.
	s.cfg.Audit.Usage(caller, "delete", ref, mem.Version, "deleted")
	_ = s.cfg.SecureLog.Record(caller, "delete", ref, mem.Version, "deleted", nil, nil)

	if err := s.cfg.Store.Delete(id); err != nil {
		s.fail(w, r, http.StatusInternalServerError, "delete failed")
		return
	}

	// Sweep retained records: associative content goes, hashes/status/version
	// stay but can no longer be re-derived because the key is wiped.
	_ = s.cfg.SecureLog.ScrubAfterDelete(ref)
	_ = s.cfg.Audit.ScrubUsage(ref)
	_ = s.cfg.Audit.ScrubFailures(ref)

	writeJSON(w, http.StatusOK, envelope{
		Caller: caller.ID,
		Level:  caller.Level.String(),
		Status: "deleted",
		Data: map[string]any{
			"memory_id":  id,
			"memory_ref": ref,
			"version":    mem.Version,
		},
	})
}

func (s *Server) handleUsage(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, envelope{
		Caller: s.caller(r).ID,
		Level:  s.caller(r).Level.String(),
		Status: "ok",
		Data:   s.cfg.Audit.UsageEvents(),
	})
}

func (s *Server) handleFailures(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, envelope{
		Caller: s.caller(r).ID,
		Level:  s.caller(r).Level.String(),
		Status: "ok",
		Data:   s.cfg.Audit.FailureEvents(),
	})
}

func (s *Server) handleLog(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, envelope{
		Caller: s.caller(r).ID,
		Level:  s.caller(r).Level.String(),
		Status: "ok",
		Data:   s.cfg.SecureLog.Events(),
	})
}

// handleMockSensitive runs the local mock: it simulates an upstream component
// emitting sensitive memory content. Every emitted line is forced through the
// masking pipeline first, so the generated log/debug output contains only
// redacted values and hashes.
func (s *Server) handleMockSensitive(w http.ResponseWriter, r *http.Request) {
	caller := s.caller(r)
	var req createRequest
	if err := decodeBody(r, &req); err != nil || len(req.Fields) == 0 {
		s.fail(w, r, http.StatusBadRequest, "invalid or empty mock payload")
		return
	}

	fields := toFields(req.Fields)
	views, failures := s.cfg.Masker.MaskFields(fields, caller.Level)
	key, _ := correl.NewMemoryKey()
	id, version, _ := s.cfg.Store.Create(fields, key)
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
	_ = s.cfg.SecureLog.Record(caller, "mock_sensitive_log", ref, version, status, views, failures)
	s.cfg.Audit.Usage(caller, "mock_sensitive_log", ref, version, status)

	writeJSON(w, http.StatusCreated, envelope{
		Caller: caller.ID,
		Level:  caller.Level.String(),
		Status: status,
		Data: map[string]any{
			"memory_id":        id,
			"memory_ref":       ref,
			"version":          version,
			"emitted_masked":   views,
			"masking_failures": failures,
		},
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
