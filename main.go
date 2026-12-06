// Command tempctx runs the temporary-context lifecycle service.
//
//	go run . -addr :8080   # HTTP service
//	go run . -demo         # local mock of interrupt/renewal/cleanup
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/http"
	"time"

	"tempctx/memory"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	demo := flag.Bool("demo", false, "run local mock simulation instead of serving")
	dataDir := flag.String("data", "data", "directory for batched JSON archives")
	flag.Parse()

	arch, err := memory.NewArchiver(*dataDir, 2)
	if err != nil {
		log.Fatal(err)
	}
	perms := memory.RoleMap{
		"ops":    {memory.RoleOperator, memory.RoleUser},
		"system": {memory.RoleOperator},
		"alice":  {memory.RoleUser},
	}
	store := memory.NewStore(perms, arch)

	if *demo {
		runDemo(store, arch)
		return
	}
	log.Printf("tempctx listening on %s (archive dir %s)", *addr, *dataDir)
	log.Fatal(http.ListenAndServe(*addr, newHandler(store, arch)))
}

func newHandler(s *memory.Store, arch *memory.Archiver) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /entries", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID               string `json:"id"`
			TaskID           string `json:"taskId"`
			Kind             string `json:"kind"`
			Content          string `json:"content"`
			Evidence         string `json:"evidence"`
			RetentionSeconds int    `json:"retentionSeconds"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		err := s.Put(memory.Entry{
			ID: req.ID, TaskID: req.TaskID, Kind: memory.Kind(req.Kind),
			Content: req.Content, Evidence: req.Evidence,
			Retention: time.Duration(req.RetentionSeconds) * time.Second,
		})
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]string{"status": "stored"})
	})
	mux.HandleFunc("GET /tasks/{task}/entries", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.List(r.PathValue("task")))
	})
	mux.HandleFunc("POST /tasks/{task}/end", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			CountdownSeconds int `json:"countdownSeconds"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		s.EndTask(r.PathValue("task"), time.Duration(req.CountdownSeconds)*time.Second)
		writeJSON(w, http.StatusOK, map[string]string{"status": "countdown started"})
	})
	mux.HandleFunc("POST /entries/{id}/extend", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Actor      string `json:"actor"`
			AddSeconds int    `json:"addSeconds"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		rec, err := s.Extend(req.Actor, r.PathValue("id"), time.Duration(req.AddSeconds)*time.Second)
		if err != nil {
			writeErr(w, statusFor(err), err)
			return
		}
		writeJSON(w, http.StatusOK, rec)
	})
	mux.HandleFunc("POST /tasks/{task}/interrupt", func(w http.ResponseWriter, r *http.Request) {
		s.Interrupt(r.PathValue("task"), "api interrupt")
		writeJSON(w, http.StatusOK, map[string]string{"status": "interrupted"})
	})
	mux.HandleFunc("POST /tasks/{task}/resume", func(w http.ResponseWriter, r *http.Request) {
		s.Resume(r.PathValue("task"))
		writeJSON(w, http.StatusOK, map[string]string{"status": "resumed"})
	})
	mux.HandleFunc("POST /tasks/{task}/cleanup", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Operator string `json:"operator"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		rec, err := s.Cleanup(req.Operator, r.PathValue("task"))
		if err != nil {
			writeErr(w, statusFor(err), err)
			return
		}
		writeJSON(w, http.StatusOK, rec)
	})
	mux.HandleFunc("POST /leases", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID         string `json:"id"`
			TaskID     string `json:"taskId"`
			Resource   string `json:"resource"`
			TTLSeconds int    `json:"ttlSeconds"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.AddLease(memory.Lease{
			ID: req.ID, TaskID: req.TaskID, Resource: req.Resource,
			ExpiresAt: time.Now().Add(time.Duration(req.TTLSeconds) * time.Second),
		})
		writeJSON(w, http.StatusCreated, map[string]string{"status": "leased"})
	})
	mux.HandleFunc("POST /leases/{id}/release", func(w http.ResponseWriter, r *http.Request) {
		s.ReleaseLease(r.PathValue("id"))
		writeJSON(w, http.StatusOK, map[string]string{"status": "released"})
	})
	mux.HandleFunc("GET /tasks/{task}/leases", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.Leases(r.PathValue("task")))
	})
	mux.HandleFunc("GET /events", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.Events())
	})
	mux.HandleFunc("POST /archive/flush", func(w http.ResponseWriter, r *http.Request) {
		if err := arch.Flush(); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "flushed"})
	})
	return mux
}

func statusFor(err error) int {
	switch {
	case errors.Is(err, memory.ErrPermission):
		return http.StatusForbidden
	case errors.Is(err, memory.ErrActiveLease):
		return http.StatusConflict
	case errors.Is(err, memory.ErrNoSuchEntry):
		return http.StatusNotFound
	default:
		return http.StatusBadRequest
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}
