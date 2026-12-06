package httpapi

import (
	"net/http"

	"memoryreview/internal/domain"
	"memoryreview/internal/service"
)

func (s *Server) handleSubmitCandidate(w http.ResponseWriter, r *http.Request) {
	var input service.CandidateInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeDecodeError(w, err)
		return
	}
	item, err := s.service.Submit(input)
	if err != nil {
		writeError(w, err, nil)
		return
	}
	writeJSON(w, http.StatusCreated, "queued", "candidate requires human review", item)
}

func (s *Server) handleDecision(w http.ResponseWriter, r *http.Request) {
	var input service.DecisionInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeDecodeError(w, err)
		return
	}
	s.applyDecision(w, r.PathValue("id"), input)
}

func (s *Server) handleApprove(w http.ResponseWriter, r *http.Request) {
	var input service.DecisionInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeDecodeError(w, err)
		return
	}
	input.Decision = domain.DecisionApprove
	s.applyDecision(w, r.PathValue("id"), input)
}

func (s *Server) handleReject(w http.ResponseWriter, r *http.Request) {
	var input service.DecisionInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeDecodeError(w, err)
		return
	}
	input.Decision = domain.DecisionReject
	s.applyDecision(w, r.PathValue("id"), input)
}

func (s *Server) applyDecision(w http.ResponseWriter, id string, input service.DecisionInput) {
	result, err := s.service.Decide(id, input)
	data := decisionData{
		Candidate:      result.Candidate,
		Memory:         result.Memory,
		Review:         result.Review,
		InvalidatedIDs: result.InvalidatedIDs,
		Quarantined:    result.Quarantined,
		Archived:       result.Archived,
	}
	if err != nil {
		writeError(w, err, data)
		return
	}
	status := "approved"
	if result.Review.Decision == domain.DecisionReject {
		status = "rejected"
	}
	writeJSON(w, http.StatusOK, status, "human review decision persisted", data)
}

func (s *Server) handleVerifyQuarantine(w http.ResponseWriter, r *http.Request) {
	var input service.VerificationInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeDecodeError(w, err)
		return
	}
	item, err := s.service.VerifyQuarantine(r.PathValue("id"), input)
	if err != nil {
		writeError(w, err, item)
		return
	}
	writeJSON(w, http.StatusOK, "verification_recorded", "quarantine checks updated", item)
}

func (s *Server) handleMockIngest(w http.ResponseWriter, r *http.Request) {
	var input struct {
		UserID string `json:"user_id"`
		Index  *int   `json:"index,omitempty"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeDecodeError(w, err)
		return
	}
	item, err := s.service.IngestMock(input.UserID, input.Index)
	if err != nil {
		writeError(w, err, nil)
		return
	}
	writeJSON(w, http.StatusCreated, "queued", "fuzzy mock preference requires human review", item)
}

func writeDecodeError(w http.ResponseWriter, err error) {
	writeJSON(w, http.StatusBadRequest, "invalid", err.Error(), nil)
}

type decisionData struct {
	Candidate      service.ReviewItem     `json:"candidate"`
	Memory         *domain.Memory         `json:"memory,omitempty"`
	Review         domain.ReviewRecord    `json:"review"`
	InvalidatedIDs []string               `json:"invalidated_ids"`
	Quarantined    []domain.Quarantine    `json:"quarantined"`
	Archived       []domain.ArchiveRecord `json:"archived,omitempty"`
}
