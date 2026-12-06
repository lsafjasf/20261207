package httpapi

import (
	"fmt"
	"net/http"
	"time"

	"memorytrace/internal/service"
)

func (s *Server) generateAnswer(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Question        string `json:"question"`
		Caller          string `json:"caller"`
		LeaseTTLSeconds int    `json:"lease_ttl_seconds"`
	}
	if err := decodeJSON(r, &body, false); err != nil {
		writeError(w, err)
		return
	}
	ttl := time.Duration(0)
	if body.LeaseTTLSeconds > 0 {
		ttl = time.Duration(body.LeaseTTLSeconds) * time.Second
	}
	result, err := s.svc.Generate(service.GenerateRequest{
		Question: body.Question,
		Caller:   body.Caller,
		LeaseTTL: ttl,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (s *Server) listAnswers(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Answers())
}

func (s *Server) getAnswer(w http.ResponseWriter, r *http.Request) {
	answer, ok := s.svc.Answer(r.PathValue("id"))
	if !ok {
		writeError(w, fmt.Errorf("%w: answer %s", service.ErrNotFound, r.PathValue("id")))
		return
	}
	writeJSON(w, http.StatusOK, answer)
}

func (s *Server) startReview(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Actor string `json:"actor"`
	}
	if err := decodeJSON(r, &body, true); err != nil {
		writeError(w, err)
		return
	}
	answer, err := s.svc.StartReview(r.PathValue("id"), body.Actor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, answer)
}

func (s *Server) reviewProgress(w http.ResponseWriter, r *http.Request) {
	progress, err := s.svc.ReviewProgress(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, progress)
}

func (s *Server) reviewSentence(w http.ResponseWriter, r *http.Request) {
	var body service.ReviewDecisionRequest
	if err := decodeJSON(r, &body, false); err != nil {
		writeError(w, err)
		return
	}
	result, err := s.svc.ReviewSentence(r.PathValue("id"), r.PathValue("sid"), body)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) selectMemory(w http.ResponseWriter, r *http.Request) {
	var body service.SelectMemoryRequest
	if err := decodeJSON(r, &body, false); err != nil {
		writeError(w, err)
		return
	}
	result, err := s.svc.SelectMemory(r.PathValue("id"), r.PathValue("sid"), body)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) traceSentence(w http.ResponseWriter, r *http.Request) {
	trace, err := s.svc.TraceSentence(r.PathValue("id"), r.PathValue("sid"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, trace)
}

func (s *Server) traceSentenceByID(w http.ResponseWriter, r *http.Request) {
	trace, err := s.svc.TraceSentenceByID(r.PathValue("sid"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, trace)
}

func (s *Server) archiveAnswer(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Actor  string `json:"actor"`
		Reason string `json:"reason"`
	}
	if err := decodeJSON(r, &body, true); err != nil {
		writeError(w, err)
		return
	}
	archive, err := s.svc.ArchiveAnswer(r.PathValue("id"), body.Actor, body.Reason)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, archive)
}

func (s *Server) deleteAnswer(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Actor  string `json:"actor"`
		Reason string `json:"reason"`
	}
	if err := decodeJSON(r, &body, true); err != nil {
		writeError(w, err)
		return
	}
	result, err := s.svc.DeleteAnswer(r.PathValue("id"), body.Actor, body.Reason)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
