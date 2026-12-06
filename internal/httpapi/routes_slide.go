package httpapi

import (
	"net/http"

	"deckflow/internal/service"
)

func (h *Handler) createSlide(w http.ResponseWriter, r *http.Request) {
	var req service.CreateSlideRequest
	if err := decode(r, &req); err != nil {
		writeError(w, badJSON(err))
		return
	}
	slide, err := h.svc.CreateSlide(callerFrom(r), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, slide)
}

func (h *Handler) listSlides(w http.ResponseWriter, r *http.Request) {
	slides, err := h.svc.ListSlides(callerFrom(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, slides)
}

func (h *Handler) getSlide(w http.ResponseWriter, r *http.Request) {
	slide, err := h.svc.GetSlide(callerFrom(r), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, slide)
}

func (h *Handler) updateSlide(w http.ResponseWriter, r *http.Request) {
	var req service.UpdateSlideRequest
	if err := decode(r, &req); err != nil {
		writeError(w, badJSON(err))
		return
	}
	slide, err := h.svc.UpdateSlide(callerFrom(r), r.PathValue("id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, slide)
}

func (h *Handler) confirmSlide(w http.ResponseWriter, r *http.Request) {
	slide, err := h.svc.ConfirmSlide(callerFrom(r), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, slide)
}

func (h *Handler) reopenSlide(w http.ResponseWriter, r *http.Request) {
	slide, err := h.svc.ReopenSlide(callerFrom(r), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, slide)
}

func (h *Handler) traceSlide(w http.ResponseWriter, r *http.Request) {
	trace, err := h.svc.TraceSlide(callerFrom(r), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, trace)
}

func (h *Handler) listCandidates(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListCandidates(callerFrom(r), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) generateCandidates(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind string `json:"kind"`
	}
	if err := decode(r, &req); err != nil {
		writeError(w, badJSON(err))
		return
	}
	items, err := h.svc.GenerateCandidates(callerFrom(r), r.PathValue("id"), req.Kind)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, items)
}

func (h *Handler) createClaim(w http.ResponseWriter, r *http.Request) {
	var req service.CreateClaimRequest
	if err := decode(r, &req); err != nil {
		writeError(w, badJSON(err))
		return
	}
	claim, err := h.svc.CreateClaim(callerFrom(r), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, claim)
}

func (h *Handler) rebindClaim(w http.ResponseWriter, r *http.Request) {
	var req service.RebindClaimRequest
	if err := decode(r, &req); err != nil {
		writeError(w, badJSON(err))
		return
	}
	claim, err := h.svc.RebindClaim(callerFrom(r), r.PathValue("id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, claim)
}

func (h *Handler) handleCandidate(w http.ResponseWriter, r *http.Request) {
	var req service.HandleCandidateRequest
	if err := decode(r, &req); err != nil {
		writeError(w, badJSON(err))
		return
	}
	cand, err := h.svc.HandleCandidate(callerFrom(r), r.PathValue("id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cand)
}

func (h *Handler) deliverCitations(w http.ResponseWriter, r *http.Request) {
	rec, err := h.svc.DeliverCitations(callerFrom(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (h *Handler) deliverRewrites(w http.ResponseWriter, r *http.Request) {
	rec, err := h.svc.DeliverRewrites(callerFrom(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (h *Handler) deliverSnapshot(w http.ResponseWriter, r *http.Request) {
	rec, err := h.svc.DeliverSnapshot(callerFrom(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (h *Handler) listDeliveries(w http.ResponseWriter, r *http.Request) {
	recs, err := h.svc.ListDeliveries(callerFrom(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, recs)
}

func (h *Handler) listAudit(w http.ResponseWriter, r *http.Request) {
	entries, err := h.svc.ListAudit(callerFrom(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entries)
}
