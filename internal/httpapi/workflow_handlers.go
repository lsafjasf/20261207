package httpapi

import (
	"io"
	"net/http"

	"redaction-gateway/internal/domain"
	"redaction-gateway/internal/service"
)

type actorBody struct {
	Actor domain.Actor `json:"actor"`
}

func (s *Server) createCase(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(maxImageBytes); err != nil {
		writeError(w, r, err)
		return
	}
	file, header, err := r.FormFile("image")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]string{"message": "multipart field 'image' is required: " + err.Error()},
		})
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxImageBytes))
	if err != nil {
		writeError(w, r, err)
		return
	}
	actor := actorFromRequest(r, domain.Actor{
		ID:   r.FormValue("actor_id"),
		Role: domain.Role(r.FormValue("actor_role")),
	})
	caseRecord, err := s.svc.Ingest(r.Context(), service.IngestInput{
		Actor:    actor,
		Purpose:  domain.Purpose(r.FormValue("purpose")),
		Data:     data,
		Filename: header.Filename,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, caseRecord)
}

func (s *Server) listCases(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"cases": s.svc.ListCases()})
}

func (s *Server) getCase(w http.ResponseWriter, r *http.Request) {
	caseRecord, err := s.svc.GetCase(r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, caseRecord)
}

func (s *Server) detect(w http.ResponseWriter, r *http.Request) {
	var body actorBody
	if !decodeJSON(w, r, &body) {
		return
	}
	actor := actorFromRequest(r, body.Actor)
	caseRecord, err := s.svc.Detect(r.Context(), r.PathValue("id"), actor)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, caseRecord)
}

func (s *Server) addRegion(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Actor domain.Actor    `json:"actor"`
		Kind  domain.MaskKind `json:"kind"`
		Rect  domain.Rect     `json:"rect"`
		Label string          `json:"label"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	region, caseRecord, err := s.svc.AddManualRegion(r.PathValue("id"), service.AddRegionInput{
		Actor: actorFromRequest(r, body.Actor),
		Kind:  body.Kind,
		Rect:  body.Rect,
		Label: body.Label,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"region": region, "case": caseRecord})
}

func (s *Server) reviewRegion(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Actor    domain.Actor `json:"actor"`
		Rect     *domain.Rect `json:"rect"`
		Decision string       `json:"decision"`
		Note     string       `json:"note"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	caseRecord, err := s.svc.ReviewBoundary(r.PathValue("id"), r.PathValue("regionID"), service.ReviewRegionInput{
		Actor:    actorFromRequest(r, body.Actor),
		Rect:     body.Rect,
		Decision: body.Decision,
		Note:     body.Note,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, caseRecord)
}

func (s *Server) confirmReview(w http.ResponseWriter, r *http.Request) {
	var body actorBody
	if !decodeJSON(w, r, &body) {
		return
	}
	caseRecord, err := s.svc.ConfirmReview(r.PathValue("id"), actorFromRequest(r, body.Actor))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, caseRecord)
}

func (s *Server) redact(w http.ResponseWriter, r *http.Request) {
	var body actorBody
	if !decodeJSON(w, r, &body) {
		return
	}
	caseRecord, err := s.svc.Redact(r.Context(), r.PathValue("id"), actorFromRequest(r, body.Actor))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, caseRecord)
}

func (s *Server) invokeModel(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Actor domain.Actor `json:"actor"`
		Model string       `json:"model"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	caseRecord, call, err := s.svc.InvokeModel(r.Context(), r.PathValue("id"), body.Model, actorFromRequest(r, body.Actor))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"case": caseRecord, "model_call": call})
}
