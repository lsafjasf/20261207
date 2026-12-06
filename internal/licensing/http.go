package licensing

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// Handler exposes the staged-approval admin API.
type Handler struct {
	svc *Service
	st  *Store
	mux *http.ServeMux
}

func NewHandler(svc *Service, st *Store) *Handler {
	h := &Handler{svc: svc, st: st, mux: http.NewServeMux()}
	h.mux.HandleFunc("GET /assets", h.listAssets)
	h.mux.HandleFunc("GET /assets/{id}/derived", h.listDerived)
	h.mux.HandleFunc("POST /assets/{id}/license-changes", h.requestChange)
	h.mux.HandleFunc("GET /license-changes/{id}", h.getChange)
	h.mux.HandleFunc("POST /license-changes/{id}/review", h.beginReview)
	h.mux.HandleFunc("POST /license-changes/{id}/items/{derivedId}/replacement", h.requestReplacement)
	h.mux.HandleFunc("POST /license-changes/{id}/items/{derivedId}/approve", h.approveItem)
	h.mux.HandleFunc("POST /license-changes/{id}/approve", h.approveChange)
	h.mux.HandleFunc("POST /license-changes/{id}/finalize", h.finalize)
	h.mux.HandleFunc("POST /derived/{id}/export", h.export)
	h.mux.HandleFunc("GET /exports", h.listExports)
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	code := http.StatusBadRequest
	if errors.Is(err, ErrNotFound) {
		code = http.StatusNotFound
	} else if errors.Is(err, ErrStageOrder) || errors.Is(err, ErrPendingItems) || errors.Is(err, ErrUnresolvedItems) {
		code = http.StatusConflict
	}
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func (h *Handler) listAssets(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.st.Assets())
}

func (h *Handler) listDerived(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.st.DerivedForAsset(r.PathValue("id")))
}

func (h *Handler) requestChange(w http.ResponseWriter, r *http.Request) {
	var body struct {
		NewLicense string `json:"newLicense"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.NewLicense) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "newLicense required"})
		return
	}
	cr, err := h.svc.RequestChange(r.PathValue("id"), body.NewLicense)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, cr)
}

func (h *Handler) getChange(w http.ResponseWriter, r *http.Request) {
	cr, err := h.st.Change(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cr)
}

func (h *Handler) beginReview(w http.ResponseWriter, r *http.Request) {
	cr, err := h.svc.BeginItemReview(r.PathValue("id"))
	h.respond(w, cr, err)
}

func (h *Handler) requestReplacement(w http.ResponseWriter, r *http.Request) {
	cr, err := h.svc.RequestReplacement(r.PathValue("id"), r.PathValue("derivedId"))
	h.respond(w, cr, err)
}

func (h *Handler) approveItem(w http.ResponseWriter, r *http.Request) {
	cr, err := h.svc.ApproveItem(r.PathValue("id"), r.PathValue("derivedId"))
	h.respond(w, cr, err)
}

func (h *Handler) approveChange(w http.ResponseWriter, r *http.Request) {
	cr, err := h.svc.ApproveChange(r.PathValue("id"))
	h.respond(w, cr, err)
}

func (h *Handler) finalize(w http.ResponseWriter, r *http.Request) {
	cr, err := h.svc.Finalize(r.PathValue("id"))
	h.respond(w, cr, err)
}

func (h *Handler) respond(w http.ResponseWriter, cr *ChangeRequest, err error) {
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cr)
}

func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	rec, err := h.svc.Export(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (h *Handler) listExports(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.st.Exports())
}
