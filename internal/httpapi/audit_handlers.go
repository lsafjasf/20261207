package httpapi

import (
	"fmt"
	"net/http"
	"path/filepath"

	"redaction-gateway/internal/domain"
)

func (s *Server) requestOriginalAccess(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Actor  domain.Actor `json:"actor"`
		Reason string       `json:"reason"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	caseRecord, access, receipt, err := s.svc.RequestOriginalAccess(
		r.PathValue("id"), actorFromRequest(r, body.Actor), body.Reason)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"case":         caseRecord,
		"access":       access,
		"receipt":      receipt,
		"download_url": fmt.Sprintf("/v1/cases/%s/original?grant_id=%s", caseRecord.ID, access.ID),
	})
}

func (s *Server) downloadOriginal(w http.ResponseWriter, r *http.Request) {
	grantID := r.URL.Query().Get("grant_id")
	caseRecord, access, data, err := s.svc.OpenOriginal(r.PathValue("id"), grantID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(data))
	w.Header().Set("Content-Disposition", fmt.Sprintf(
		`attachment; filename="original-%s%s"`, r.PathValue("id"), filepath.Ext(caseRecord.OriginalPath)))
	w.Header().Set("X-Original-SHA256", access.OriginalSHA256)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) listReceipts(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"receipts": s.svc.ListReceipts()})
}

func (s *Server) listPolicies(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"active":   s.svc.ActivePolicy(),
		"policies": s.svc.Policies(),
	})
}

func (s *Server) listPolicyEvents(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"events": s.svc.PolicyEvents()})
}

func (s *Server) rollbackPolicy(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Actor   domain.Actor `json:"actor"`
		Version string       `json:"version"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	from, to, receipt, err := s.svc.RollbackPolicy(actorFromRequest(r, body.Actor), body.Version)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"from":    from,
		"to":      to,
		"receipt": receipt,
	})
}
