package httpapi

import (
	"net/http"

	"speakerdesk/domain"
)

func (s *Server) routes() {
	s.mux.HandleFunc("GET /health", s.health)

	s.mux.HandleFunc("POST /api/speakers", s.addSpeaker)
	s.mux.HandleFunc("GET /api/speakers", s.listSpeakers)

	s.mux.HandleFunc("POST /api/ingest", s.ingest)
	s.mux.HandleFunc("GET /api/utterances", s.listUtterances)
	s.mux.HandleFunc("GET /api/utterances/{id}", s.getUtterance)

	s.mux.HandleFunc("POST /api/utterances/{id}/voice", s.bindVoice)
	s.mux.HandleFunc("POST /api/utterances/{id}/manual-hint", s.manualHint)
	s.mux.HandleFunc("POST /api/utterances/{id}/candidates", s.generateCandidates)
	s.mux.HandleFunc("POST /api/utterances/{id}/candidates/{candId}/decision", s.decideCandidate)
	s.mux.HandleFunc("POST /api/utterances/{id}/reassign", s.reassign)

	s.mux.HandleFunc("POST /api/leases", s.acquireLease)
	s.mux.HandleFunc("POST /api/leases/{id}/release", s.releaseLease)
	s.mux.HandleFunc("GET /api/leases", s.listLeases)

	s.mux.HandleFunc("POST /api/checkpoints", s.createCheckpoint)
	s.mux.HandleFunc("GET /api/checkpoints", s.listCheckpoints)
	s.mux.HandleFunc("POST /api/checkpoints/{id}/restore", s.restoreCheckpoint)

	s.mux.HandleFunc("GET /api/revisions", s.listRevisions)
	s.mux.HandleFunc("GET /api/summaries", s.listSummaries)
	s.mux.HandleFunc("GET /api/batches", s.listBatches)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type speakerReq struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Embedding []float64 `json:"embedding"`
}

func (s *Server) addSpeaker(w http.ResponseWriter, r *http.Request) {
	var req speakerReq
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.ID == "" || req.Name == "" {
		writeError(w, http.StatusBadRequest, errMissingField("id and name required"))
		return
	}
	if err := s.svc.AddSpeaker(domain.Speaker{ID: req.ID, Name: req.Name}, req.Embedding); err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": req.ID})
}

func (s *Server) listSpeakers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Speakers())
}

func (s *Server) ingest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Segments []domain.Segment `json:"segments"`
	}
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	res, err := s.svc.Ingest(req.Segments)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) listUtterances(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Utterances())
}

func (s *Server) getUtterance(w http.ResponseWriter, r *http.Request) {
	u, err := s.svc.Utterance(r.PathValue("id"))
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

type voiceReq struct {
	Embedding []float64 `json:"embedding"`
}

func (s *Server) bindVoice(w http.ResponseWriter, r *http.Request) {
	var req voiceReq
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.svc.BindSegmentVoice(r.PathValue("id"), req.Embedding)
	writeJSON(w, http.StatusOK, map[string]string{"status": "bound"})
}

func (s *Server) manualHint(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SpeakerID string `json:"speakerId"`
	}
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.svc.AddManualHint(r.PathValue("id"), req.SpeakerID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "recorded"})
}

func errMissingField(msg string) error { return &simpleError{msg: msg} }

type simpleError struct{ msg string }

func (e *simpleError) Error() string { return e.msg }
