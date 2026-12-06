package httpapi

import (
	"net/http"

	"voicetask/internal/domain"
	"voicetask/internal/pipeline"
)

type ingestResponse struct {
	Submission *domain.Submission `json:"submission"`
	Merged     bool               `json:"merged_duplicate"`
}

func (s *Server) ingest(w http.ResponseWriter, r *http.Request) {
	var req pipeline.VoiceRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if req.AudioID == "" || req.Speaker.ID == "" || req.PseudoText == "" {
		writeError(w, http.StatusBadRequest, "audio_id, speaker.id and pseudo_text are required")
		return
	}
	sub, merged, err := s.pipe.Ingest(req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, ingestResponse{Submission: sub, Merged: merged})
}

func (s *Server) getSubmission(w http.ResponseWriter, r *http.Request) {
	sub, err := s.pipe.GetSubmission(r.PathValue("id"))
	if err != nil {
		writeError(w, statusFor(err), "submission not found")
		return
	}
	writeJSON(w, http.StatusOK, sub)
}

type decisionRequest struct {
	Confirm bool   `json:"confirm"`
	Actor   string `json:"actor"`
}

func (s *Server) decide(w http.ResponseWriter, r *http.Request) {
	var body decisionRequest
	if err := decode(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	item, err := s.pipe.DecideItem(r.PathValue("id"), pipeline.Decision{
		ItemID: r.PathValue("itemID"), Confirm: body.Confirm, Actor: body.Actor,
	})
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, item)
}

type finalizeRequest struct {
	Actor string `json:"actor"`
}

func (s *Server) finalize(w http.ResponseWriter, r *http.Request) {
	var body finalizeRequest
	if err := decode(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	record, err := s.pipe.Finalize(r.PathValue("id"), body.Actor)
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	status := http.StatusCreated
	if record.Blocked != nil {
		status = http.StatusUnprocessableEntity
	}
	writeJSON(w, status, record)
}

func (s *Server) listContacts(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"contacts": s.pipe.Contacts()})
}

func (s *Server) addContact(w http.ResponseWriter, r *http.Request) {
	var contact domain.Contact
	if err := decode(r, &contact); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if contact.ID == "" || contact.Name == "" {
		writeError(w, http.StatusBadRequest, "id and name are required")
		return
	}
	s.pipe.AddContact(contact)
	writeJSON(w, http.StatusCreated, contact)
}
