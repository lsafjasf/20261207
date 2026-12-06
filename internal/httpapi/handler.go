package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"feedback/deckpatch/internal/service"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

// Routes 注册全部端点（Go 1.22+ 增强版 ServeMux，标准库实现）。
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("GET /v1/decks", h.listDecks)
	mux.HandleFunc("GET /v1/decks/{id}", h.getDeck)
	mux.HandleFunc("POST /v1/annotations/ingest", h.ingest)
	mux.HandleFunc("GET /v1/annotations", h.listAnnotations)
	mux.HandleFunc("GET /v1/annotations/{id}", h.getAnnotation)
	mux.HandleFunc("POST /v1/annotations/{id}/accept", h.accept)
	mux.HandleFunc("POST /v1/annotations/{id}/reject", h.reject)
	mux.HandleFunc("POST /v1/evidence/{id}/withdraw", h.withdraw)
	mux.HandleFunc("GET /v1/evidence", h.listEvidence)
	mux.HandleFunc("GET /v1/snapshots", h.listSnapshots)
	mux.HandleFunc("GET /v1/rollback-points", h.listRollbacks)
	mux.HandleFunc("GET /v1/leases", h.listLeases)
	return mux
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) listDecks(w http.ResponseWriter, _ *http.Request) {
	decks, err := h.svc.ListDecks()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, decks)
}

func (h *Handler) getDeck(w http.ResponseWriter, r *http.Request) {
	deck, err := h.svc.GetDeck(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, deck)
}

func (h *Handler) ingest(w http.ResponseWriter, r *http.Request) {
	var req service.IngestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
		return
	}
	if req.Lang == "" {
		req.Lang = negotiateLang(r)
	}
	ann, err := h.svc.Ingest(req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, ann)
}

func (h *Handler) listAnnotations(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.ListAnnotations(r.URL.Query().Get("deckId"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (h *Handler) getAnnotation(w http.ResponseWriter, r *http.Request) {
	ann, err := h.svc.GetAnnotation(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ann)
}

func (h *Handler) accept(w http.ResponseWriter, r *http.Request) {
	ann, err := h.svc.Accept(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ann)
}

type rejectBody struct {
	Reason string `json:"reason"`
}

func (h *Handler) reject(w http.ResponseWriter, r *http.Request) {
	var body rejectBody
	if r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
			return
		}
	}
	ann, err := h.svc.Reject(r.PathValue("id"), body.Reason)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ann)
}

func (h *Handler) withdraw(w http.ResponseWriter, r *http.Request) {
	ev, err := h.svc.WithdrawEvidence(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ev)
}

func (h *Handler) listEvidence(w http.ResponseWriter, _ *http.Request) {
	rows, err := h.svc.ListEvidence()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (h *Handler) listSnapshots(w http.ResponseWriter, _ *http.Request) {
	rows, err := h.svc.ListSnapshots()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (h *Handler) listRollbacks(w http.ResponseWriter, _ *http.Request) {
	rows, err := h.svc.ListRollbacks()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (h *Handler) listLeases(w http.ResponseWriter, _ *http.Request) {
	rows, err := h.svc.ListLeases()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func negotiateLang(r *http.Request) string {
	ac := r.Header.Get("Accept-Language")
	if ac == "" {
		return ""
	}
	first := strings.Split(ac, ",")[0]
	lang := strings.Split(strings.TrimSpace(first), ";")[0]
	return strings.ToLower(lang)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, service.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, service.ErrConflict),
		errors.Is(err, service.ErrLeaseHeld):
		status = http.StatusConflict
	case errors.Is(err, service.ErrEvidenceStale),
		errors.Is(err, service.ErrEvidenceGone),
		errors.Is(err, service.ErrLeaseExpired),
		errors.Is(err, service.ErrInvalidLease),
		errors.Is(err, service.ErrPageInvalid):
		status = http.StatusUnprocessableEntity
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
