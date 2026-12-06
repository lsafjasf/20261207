package review

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// Handler exposes the service over HTTP using only the standard library.
type Handler struct {
	svc *Service
	rv  Reviewer
	mux *http.ServeMux
}

func NewHandler(svc *Service) *Handler {
	h := &Handler{svc: svc, rv: MockReviewer{}, mux: http.NewServeMux()}
	h.mux.HandleFunc("POST /rules", h.createRule)
	h.mux.HandleFunc("GET /rules/{id}", h.getRule)
	h.mux.HandleFunc("POST /rules/{id}/enable", h.enableRule)
	h.mux.HandleFunc("POST /rules/{id}/update", h.updateRule)
	h.mux.HandleFunc("POST /rules/{id}/rollback", h.rollbackRule)
	h.mux.HandleFunc("POST /rules/{id}/ignore", h.ignoreRule)
	h.mux.HandleFunc("POST /scan", h.scan)
	h.mux.HandleFunc("GET /comments", h.queryComments)
	h.mux.HandleFunc("POST /comments/{id}/feedback", h.feedback)
	h.mux.HandleFunc("POST /comments/{id}/fix", h.attachFix)
	h.mux.HandleFunc("GET /audit", h.audit)
	h.mux.HandleFunc("GET /reruns", h.reruns)
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	switch {
	case errors.Is(err, ErrRuleNotFound), errors.Is(err, ErrCommentNotFound):
		status = http.StatusNotFound
	case errors.Is(err, ErrNotEnoughSamples), errors.Is(err, ErrSuspended):
		status = http.StatusConflict
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return false
	}
	return true
}

func (h *Handler) createRule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name              string `json:"name"`
		Pattern           string `json:"pattern"`
		Message           string `json:"message"`
		MinSamples        int    `json:"min_samples"`
		MaxFalsePositives int    `json:"max_false_positives"`
	}
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Pattern) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name and pattern are required"})
		return
	}
	rule, err := h.svc.CreateRule(req.Name, req.Pattern, req.Message, req.MinSamples, req.MaxFalsePositives)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rule)
}

func (h *Handler) getRule(w http.ResponseWriter, r *http.Request) {
	rule, err := h.svc.GetRule(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (h *Handler) enableRule(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.EnableRule(r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "active"})
}

func (h *Handler) updateRule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Pattern string `json:"pattern"`
		Message string `json:"message"`
		Note    string `json:"note"`
	}
	if !decode(w, r, &req) {
		return
	}
	ver, err := h.svc.UpdateRule(r.PathValue("id"), req.Pattern, req.Message, req.Note)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ver)
}

func (h *Handler) rollbackRule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ToVersion int `json:"to_version"`
	}
	if !decode(w, r, &req) {
		return
	}
	ver, err := h.svc.RollbackRule(r.PathValue("id"), req.ToVersion)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ver)
}

func (h *Handler) ignoreRule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CommentID string `json:"comment_id"`
		Reason    string `json:"reason"`
	}
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "reason is required"})
		return
	}
	if err := h.svc.IgnoreRule(r.PathValue("id"), req.CommentID, req.Reason); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ignored"})
}

func (h *Handler) scan(w http.ResponseWriter, r *http.Request) {
	var req ScanRequest
	if !decode(w, r, &req) {
		return
	}
	comments, err := h.svc.Scan(req, h.rv)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, comments)
}

func (h *Handler) queryComments(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	comments, err := h.svc.QueryComments(q.Get("rule_id"), q.Get("repo"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, comments)
}

func (h *Handler) feedback(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Confirmed bool `json:"confirmed"`
	}
	if !decode(w, r, &req) {
		return
	}
	if err := h.svc.RecordFeedback(r.PathValue("id"), req.Confirmed); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "recorded"})
}

func (h *Handler) attachFix(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Patch string `json:"patch"`
	}
	if !decode(w, r, &req) {
		return
	}
	fix, err := h.svc.AttachFix(r.PathValue("id"), req.Patch)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, fix)
}

func (h *Handler) audit(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.svc.AuditLog())
}

func (h *Handler) reruns(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.svc.RerunJobs())
}
