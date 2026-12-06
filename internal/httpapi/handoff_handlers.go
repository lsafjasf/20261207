package httpapi

import (
	"net/http"

	"handoff-gateway/internal/domain"
	"handoff-gateway/internal/service"
)

type handoffRequestDTO struct {
	Actor           domain.Actor `json:"actor"`
	TaskID          string       `json:"taskId"`
	SourceAgentID   string       `json:"sourceAgentId"`
	TargetAgentID   string       `json:"targetAgentId"`
	LeaseTTLSeconds int          `json:"leaseTtlSeconds"`
}

func (d handoffRequestDTO) toService() service.HandoffRequest {
	return service.HandoffRequest{
		Actor:           d.Actor,
		TaskID:          d.TaskID,
		SourceAgentID:   d.SourceAgentID,
		TargetAgentID:   d.TargetAgentID,
		LeaseTTLSeconds: d.LeaseTTLSeconds,
	}
}

type terminalRequestDTO struct {
	Actor  domain.Actor `json:"actor"`
	Reason string       `json:"reason"`
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	var dto handoffRequestDTO
	if !decodeJSON(w, r, &dto) {
		return
	}
	dto.Actor = actorFromRequest(r, dto.Actor)
	preview, err := s.svc.PreviewHandoff(dto.toService())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, preview)
}

func (s *Server) handleCreate(w http.ResponseWriter, r *http.Request) {
	var dto handoffRequestDTO
	if !decodeJSON(w, r, &dto) {
		return
	}
	dto.Actor = actorFromRequest(r, dto.Actor)
	handoff, err := s.svc.CreateHandoff(dto.toService())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusCreated, handoff)
}

func (s *Server) handleListHandoffs(w http.ResponseWriter, _ *http.Request) {
	handoffs, err := s.svc.Handoffs()
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, map[string]any{"handoffs": handoffs, "count": len(handoffs)})
}

func (s *Server) handleGetHandoff(w http.ResponseWriter, r *http.Request) {
	handoff, err := s.svc.Handoff(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, handoff)
}

func (s *Server) handleConfirmItem(w http.ResponseWriter, r *http.Request) {
	var action service.ItemAction
	if !decodeJSON(w, r, &action) {
		return
	}
	action.Actor = actorFromRequest(r, action.Actor)
	handoff, err := s.svc.ConfirmItem(r.PathValue("id"), r.PathValue("itemID"), action)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, handoff)
}

func (s *Server) handleRejectItem(w http.ResponseWriter, r *http.Request) {
	var action service.ItemAction
	if !decodeJSON(w, r, &action) {
		return
	}
	action.Actor = actorFromRequest(r, action.Actor)
	handoff, err := s.svc.RejectItem(r.PathValue("id"), r.PathValue("itemID"), action)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, handoff)
}

func (s *Server) handleActivate(w http.ResponseWriter, r *http.Request) {
	actor, ok := decodeOptionalActor(w, r)
	if !ok {
		return
	}
	handoff, err := s.svc.ActivateHandoff(r.PathValue("id"), actor)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, handoff)
}

func (s *Server) handleFail(w http.ResponseWriter, r *http.Request) {
	var dto terminalRequestDTO
	if r.ContentLength != 0 && !decodeJSON(w, r, &dto) {
		return
	}
	dto.Actor = actorFromRequest(r, dto.Actor)
	handoff, err := s.svc.FailHandoff(r.PathValue("id"), dto.Actor, dto.Reason)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, handoff)
}

func (s *Server) handleComplete(w http.ResponseWriter, r *http.Request) {
	actor, ok := decodeOptionalActor(w, r)
	if !ok {
		return
	}
	handoff, err := s.svc.CompleteHandoff(r.PathValue("id"), actor)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, handoff)
}

func (s *Server) handleRevoke(w http.ResponseWriter, r *http.Request) {
	var dto terminalRequestDTO
	if r.ContentLength != 0 && !decodeJSON(w, r, &dto) {
		return
	}
	dto.Actor = actorFromRequest(r, dto.Actor)
	handoff, err := s.svc.RevokeHandoff(r.PathValue("id"), dto.Actor, dto.Reason)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, handoff)
}

func (s *Server) handleRecall(w http.ResponseWriter, r *http.Request) {
	var req service.RecallRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Actor = actorFromRequest(r, req.Actor)
	result, err := s.svc.Recall(req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, result)
}
