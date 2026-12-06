package server

import (
	"encoding/json"
	"net/http"
	"runtime/debug"

	"taskmemory/internal/memory"
	"taskmemory/internal/mock"
)

// Response is the versioned envelope returned by every endpoint.
type Response struct {
	ServiceVersion string `json:"service_version"`
	GoVersion      string `json:"go_version"`
	SchemaVersion  int    `json:"schema_version"`
	Status         string `json:"status"`
	Detail         string `json:"detail,omitempty"`
	Data           any    `json:"data,omitempty"`
}

// TaskView bundles task state with its citation sources.
type TaskView struct {
	Task      *memory.TaskState  `json:"task"`
	Citations []memory.SourceRef `json:"citations"`
}

func goVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.GoVersion != "" {
		return info.GoVersion
	}
	return "unknown"
}

func writeJSON(w http.ResponseWriter, code int, status, detail string, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(Response{
		ServiceVersion: ServiceVersion,
		GoVersion:      goVersion(),
		SchemaVersion:  memory.SchemaVersion,
		Status:         status,
		Detail:         detail,
		Data:           data,
	})
}

// Handler wires all routes onto a fresh mux (Go 1.22+ method-aware patterns).
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("POST /v1/messages", s.handleSubmit)
	mux.HandleFunc("POST /v1/mock/ingest", s.handleMockIngest)
	mux.HandleFunc("POST /v1/mock/rewind", s.handleMockRewind)
	mux.HandleFunc("GET /v1/tasks", s.handleTasks)
	mux.HandleFunc("GET /v1/tasks/{id}", s.handleTask)
	mux.HandleFunc("GET /v1/tasks/{id}/history", s.handleHistory)
	mux.HandleFunc("POST /v1/tasks/{id}/complete", s.handleComplete)
	mux.HandleFunc("POST /v1/sweep", s.handleSweep)
	return mux
}

func (s *Service) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, "ok", "service healthy", map[string]any{
		"service_version": ServiceVersion,
		"schema_version":  memory.SchemaVersion,
	})
}

func (s *Service) handleSubmit(w http.ResponseWriter, r *http.Request) {
	var msg memory.Message
	if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
		writeJSON(w, http.StatusBadRequest, "error", "invalid JSON body: "+err.Error(), nil)
		return
	}
	res, err := s.Submit(msg)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, "error", err.Error(), nil)
		return
	}
	code := http.StatusOK
	if res.Status == memory.StatusLateRejected {
		code = http.StatusConflict
	}
	writeJSON(w, code, res.Status, res.Detail, map[string]any{
		"compaction_ran": res.CompactionRan,
		"task":           res.Task,
	})
}

func (s *Service) handleMockIngest(w http.ResponseWriter, _ *http.Request) {
	msg, res, err := s.IngestMock()
	if err == mock.ErrExhausted {
		writeJSON(w, http.StatusOK, "exhausted", "mock source exhausted; rewind to replay", nil)
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, "error", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, res.Status, res.Detail, map[string]any{
		"message":        msg,
		"compaction_ran": res.CompactionRan,
		"task":           res.Task,
	})
}

func (s *Service) handleMockRewind(w http.ResponseWriter, _ *http.Request) {
	run := s.RewindMock()
	writeJSON(w, http.StatusOK, "rewound", "mock delivery run advanced", map[string]any{"run": run})
}

func (s *Service) handleTasks(w http.ResponseWriter, _ *http.Request) {
	ids := s.Tasks()
	writeJSON(w, http.StatusOK, "ok", "", map[string]any{"task_ids": ids})
}

func (s *Service) handleTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	task, citations, ok := s.Task(id)
	if !ok {
		if stone, dead := s.Tombstone(id); dead {
			writeJSON(w, http.StatusGone, "tombstoned",
				"task completed and swept; late writes rejected", stone)
			return
		}
		writeJSON(w, http.StatusNotFound, "unknown", "task not found: "+id, nil)
		return
	}
	writeJSON(w, http.StatusOK, "ok", "", TaskView{Task: task, Citations: citations})
}

func (s *Service) handleHistory(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	task, _, ok := s.Task(id)
	if !ok {
		if _, dead := s.Tombstone(id); dead {
			writeJSON(w, http.StatusGone, "tombstoned", "history archived in JSON delivery", nil)
			return
		}
		writeJSON(w, http.StatusNotFound, "unknown", "task not found: "+id, nil)
		return
	}
	writeJSON(w, http.StatusOK, "ok", "", map[string]any{
		"task_id": id,
		"history": task.History,
	})
}

func (s *Service) handleComplete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	task, err := s.Complete(id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, "unknown", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, memory.StatusTaskCompleted,
		"task marked complete; subsequent writes rejected", task)
}

func (s *Service) handleSweep(w http.ResponseWriter, _ *http.Request) {
	archived, err := s.Sweep()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, "error", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, "swept", "completed tasks outside retention archived to JSON",
		map[string]any{"archived_count": len(archived), "archived": archived})
}
