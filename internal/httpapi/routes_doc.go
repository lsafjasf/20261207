package httpapi

import (
	"net/http"

	"deckflow/internal/service"
)

func (h *Handler) getWorkflow(w http.ResponseWriter, r *http.Request) {
	view, err := h.svc.GetWorkflow(callerFrom(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *Handler) advanceWorkflow(w http.ResponseWriter, r *http.Request) {
	deck, err := h.svc.AdvanceStage(callerFrom(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, deck)
}

func (h *Handler) ingestDocument(w http.ResponseWriter, r *http.Request) {
	var req service.IngestRequest
	if err := decode(r, &req); err != nil {
		writeError(w, badJSON(err))
		return
	}
	doc, err := h.svc.IngestDocument(callerFrom(r), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, doc)
}

func (h *Handler) listDocuments(w http.ResponseWriter, r *http.Request) {
	docs, err := h.svc.ListDocuments(callerFrom(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, docs)
}

func (h *Handler) updateDocument(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paragraphs []service.ParagraphInput `json:"paragraphs"`
	}
	if err := decode(r, &req); err != nil {
		writeError(w, badJSON(err))
		return
	}
	impact, err := h.svc.UpdateDocument(callerFrom(r), r.PathValue("id"), req.Paragraphs)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, impact)
}

func (h *Handler) getVersion(w http.ResponseWriter, r *http.Request) {
	version, paras, err := h.svc.GetVersion(callerFrom(r), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": version, "paragraphs": paras})
}

func (h *Handler) createEvidence(w http.ResponseWriter, r *http.Request) {
	var req service.CreateEvidenceRequest
	if err := decode(r, &req); err != nil {
		writeError(w, badJSON(err))
		return
	}
	ev, err := h.svc.CreateEvidence(callerFrom(r), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, ev)
}

func (h *Handler) listEvidence(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListEvidence(callerFrom(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) deleteEvidence(w http.ResponseWriter, r *http.Request) {
	ev, err := h.svc.DeleteEvidence(callerFrom(r), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ev)
}
