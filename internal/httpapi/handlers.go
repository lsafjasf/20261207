package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"memorymerge/internal/memory"
)

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(value)
}

func writeAPIError(w http.ResponseWriter, err error) {
	var de *memory.DomainError
	if errors.As(err, &de) {
		writeJSON(w, statusForCode(de.Code), map[string]any{"error": de})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]any{
		"error": map[string]string{"code": "internal", "message": err.Error()},
	})
}

func statusForCode(code string) int {
	switch code {
	case memory.CodeInvalidInput, memory.CodeBadToken:
		return http.StatusBadRequest
	case memory.CodeSessionNotFound, memory.CodeMemoryNotFound,
		memory.CodeConflictNotFound, memory.CodeOperationNotFound:
		return http.StatusNotFound
	case memory.CodeSessionDeleted, memory.CodeOperationState,
		memory.CodeOperationExpired, memory.CodeKindMismatch,
		memory.CodeConflictNotOpen:
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return memory.NewDomainError(memory.CodeInvalidInput, "请求体为空")
		}
		return memory.NewDomainError(memory.CodeInvalidInput, "JSON 解析失败: "+err.Error())
	}
	return nil
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "memorymerge"})
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Stats())
}

func (s *Server) handleIngest(w http.ResponseWriter, r *http.Request) {
	var in memory.SessionInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeAPIError(w, err)
		return
	}
	result, err := s.svc.IngestSession(in)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"sessions": s.svc.ListSessions()})
}

func (s *Server) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	session, err := s.svc.DeleteSession(r.PathValue("id"))
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"session": session})
}

func (s *Server) handleListMemories(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := memory.Filter{Kind: memory.Kind(q.Get("kind")), Status: q.Get("status"), Query: q.Get("q")}
	if filter.Kind != "" && !filter.Kind.Valid() {
		writeAPIError(w, memory.NewDomainError(memory.CodeInvalidInput, "未知 kind: "+string(filter.Kind)))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"memories": s.svc.ListMemories(filter)})
}

func (s *Server) handleGetMemory(w http.ResponseWriter, r *http.Request) {
	mem, err := s.svc.GetMemory(r.PathValue("id"))
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"memory": mem})
}

func (s *Server) handleListConflicts(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"conflicts": s.svc.ListConflicts(r.URL.Query().Get("status"))})
}

func (s *Server) handleGetConflict(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	for _, c := range s.svc.ListConflicts("") {
		if c.ID == id {
			writeJSON(w, http.StatusOK, map[string]any{"conflict": c})
			return
		}
	}
	writeAPIError(w, memory.NewDomainError(memory.CodeConflictNotFound, "冲突不存在: "+id))
}

func (s *Server) handleListOperations(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"operations": s.svc.ListOperations()})
}

func (s *Server) handleGetOperation(w http.ResponseWriter, r *http.Request) {
	op, err := s.svc.GetOperation(r.PathValue("id"))
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"operation": op})
}

func (s *Server) handlePrepareOperation(w http.ResponseWriter, r *http.Request) {
	var req memory.OperationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeAPIError(w, err)
		return
	}
	plan, err := s.svc.PrepareOperation(req)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"operation": plan})
}

type confirmRequest struct {
	Token string `json:"token"`
}

func (s *Server) handleConfirmOperation(w http.ResponseWriter, r *http.Request) {
	var req confirmRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeAPIError(w, err)
		return
	}
	plan, err := s.svc.ConfirmOperation(r.PathValue("id"), req.Token)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"operation": plan})
}

func (s *Server) handleCancelOperation(w http.ResponseWriter, r *http.Request) {
	plan, err := s.svc.CancelOperation(r.PathValue("id"))
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"operation": plan})
}

type snapshotRequest struct {
	Label string `json:"label"`
}

func (s *Server) handleCreateSnapshot(w http.ResponseWriter, r *http.Request) {
	var req snapshotRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.Label == "" {
		req.Label = "api-snapshot"
	}
	snap, err := s.svc.CreateSnapshot(req.Label)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"snapshot": snap})
}

func (s *Server) handleListHistory(w http.ResponseWriter, r *http.Request) {
	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"history": s.svc.ListHistory(limit)})
}

func (s *Server) handleListFailures(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"failures": s.svc.ListFailures()})
}
