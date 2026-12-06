package httpapi

import (
	"errors"
	"io"
	"net/http"
	"time"

	"memoryd/internal/model"
)

func (s *Server) handleListMemories(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"memories": s.svc.ListMemories()})
}

func (s *Server) handleCreateMemory(w http.ResponseWriter, r *http.Request) {
	var req model.CreateMemoryRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	memory, receipt, err := s.svc.CreateMemory(req)
	if err != nil {
		writeError(w, err)
		return
	}
	status := http.StatusCreated
	if memory == nil {
		status = http.StatusConflict
	}
	writeJSON(w, status, map[string]any{"memory": memory, "receipt": receipt})
}

func (s *Server) handleGetMemory(w http.ResponseWriter, r *http.Request) {
	memory, err := s.svc.GetMemory(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, memory)
}

func (s *Server) handleReferences(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"references": s.svc.ListReferences(r.PathValue("id")),
	})
}

func (s *Server) handleDeleteMemory(w http.ResponseWriter, r *http.Request) {
	var req model.DeleteRequest
	if err := decodeOptional(r, &req); err != nil {
		writeError(w, err)
		return
	}
	result, err := s.svc.DeleteMemory(r.PathValue("id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	status := http.StatusOK
	if result.Receipt.Status == model.ReceiptFailed {
		status = http.StatusAccepted
	}
	writeJSON(w, status, result)
}

func (s *Server) handleListTombstones(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"tombstones": s.svc.ListTombstones()})
}

func (s *Server) handleGetTombstone(w http.ResponseWriter, r *http.Request) {
	tombstone, err := s.svc.GetTombstone(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tombstone)
}

func (s *Server) handleListReceipts(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"receipts": s.svc.ListReceipts()})
}

func (s *Server) handleGetReceipt(w http.ResponseWriter, r *http.Request) {
	receipt, err := s.svc.GetReceipt(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, receipt)
}

func (s *Server) handleSessionReplay(w http.ResponseWriter, r *http.Request) {
	var req model.IngestRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	req.Source = "session"
	req.SessionID = r.PathValue("id")
	result, err := s.svc.Ingest(req)
	if err != nil {
		writeError(w, err)
		return
	}
	status := http.StatusOK
	if result.Receipt.Status == model.ReceiptBlocked {
		status = http.StatusConflict
	}
	writeJSON(w, status, result)
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	var req model.IngestRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	req.Source = "import"
	result, err := s.svc.Ingest(req)
	if err != nil {
		writeError(w, err)
		return
	}
	status := http.StatusOK
	if result.Receipt.Status == model.ReceiptBlocked {
		status = http.StatusConflict
	}
	writeJSON(w, status, result)
}

func (s *Server) handleListPurges(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"purges": s.svc.ListPurges()})
}

func (s *Server) handleGetPurge(w http.ResponseWriter, r *http.Request) {
	batch, err := s.svc.GetPurge(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, batch)
}

func (s *Server) handleRetryPurge(w http.ResponseWriter, r *http.Request) {
	var req model.RetryRequest
	if err := decodeOptional(r, &req); err != nil {
		writeError(w, err)
		return
	}
	result, err := s.svc.RetryPurge(r.PathValue("id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	status := http.StatusOK
	if result.Receipt.Status == model.ReceiptFailed {
		status = http.StatusAccepted
	}
	writeJSON(w, status, result)
}

func (s *Server) handleListTasks(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"tasks": s.svc.ListTasks()})
}

func (s *Server) handleGetTask(w http.ResponseWriter, r *http.Request) {
	task, err := s.svc.GetTask(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (s *Server) handleConfirmTask(w http.ResponseWriter, r *http.Request) {
	var req model.ConfirmTaskRequest
	if err := decodeOptional(r, &req); err != nil {
		writeError(w, err)
		return
	}
	task, receipt, err := s.svc.ConfirmTask(r.PathValue("id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": task, "receipt": receipt})
}

func (s *Server) handleCreateBackup(w http.ResponseWriter, r *http.Request) {
	var req model.BackupRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	backup, err := s.svc.CreateBackup(req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, backup)
}

func (s *Server) handleListBackups(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"backups": s.svc.ListBackups()})
}

func (s *Server) handleGetBackup(w http.ResponseWriter, r *http.Request) {
	backup, err := s.svc.GetBackup(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, backup)
}

func (s *Server) handlePreviewRestore(w http.ResponseWriter, r *http.Request) {
	var req model.RestoreRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	plan, receipt, err := s.svc.PreviewRestore(req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"plan": plan, "receipt": receipt})
}

func (s *Server) handleExecuteRestore(w http.ResponseWriter, r *http.Request) {
	var req model.RestoreRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	result, err := s.svc.ExecuteRestore(req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleListRestores(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"restores": s.svc.ListRestores()})
}

func (s *Server) handleGetRestore(w http.ResponseWriter, r *http.Request) {
	record, err := s.svc.GetRestore(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, record)
}

func (s *Server) handleGetPlan(w http.ResponseWriter, r *http.Request) {
	plan, err := s.svc.GetPlan(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (s *Server) handleListHistory(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"history": s.svc.ListHistory()})
}

func (s *Server) handleGetHistory(w http.ResponseWriter, r *http.Request) {
	snapshot, err := s.svc.GetHistory(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

func (s *Server) handleListMockSummaries(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"summaries": s.svc.ListMockSummaries()})
}

func (s *Server) handleMockSummary(w http.ResponseWriter, r *http.Request) {
	summary := s.mock.ExpiredSummary(r.PathValue("id"), 1, time.Now().UTC())
	writeJSON(w, http.StatusOK, summary)
}

func decodeOptional(r *http.Request, target any) error {
	if r.Body == nil {
		return nil
	}
	err := decodeJSON(r, target)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}
