package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"nlqsql/internal/service"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

// Routes registers every endpoint on the provided mux.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", h.health)
	mux.HandleFunc("GET /v1/catalog", h.catalog)
	mux.HandleFunc("POST /v1/ask", h.ask)
	mux.HandleFunc("GET /v1/queries", h.listQueries)
	mux.HandleFunc("GET /v1/queries/{id}", h.getQuery)
	mux.HandleFunc("POST /v1/queries/{id}/revalidate", h.revalidate)
	mux.HandleFunc("PUT /v1/queries/{id}/sql", h.editSQL)
	mux.HandleFunc("POST /v1/queries/{id}/execute", h.execute)
	mux.HandleFunc("POST /v1/schema/change", h.schemaChange)
	mux.HandleFunc("POST /v1/permissions/change", h.permissionChange)
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "ok",
		"schemaVersion": h.svc.Catalog().SchemaVersion,
		"catalogHash":   h.svc.Hash(),
	})
}

func (h *Handler) catalog(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"catalog": h.svc.Catalog(), "hash": h.svc.Hash(),
	})
}

type askRequest struct {
	Question string   `json:"question"`
	Roles    []string `json:"roles"`
}

func (h *Handler) ask(w http.ResponseWriter, r *http.Request) {
	var req askRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Question) == "" {
		writeError(w, http.StatusBadRequest, "question 不能为空")
		return
	}
	if len(req.Roles) == 0 {
		req.Roles = []string{"analyst"}
	}
	res, err := h.svc.Ask(req.Question, req.Roles)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) listQueries(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"queries": h.svc.ListQueries()})
}

func (h *Handler) getQuery(w http.ResponseWriter, r *http.Request) {
	q, ok := h.svc.GetQuery(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "查询不存在")
		return
	}
	writeJSON(w, http.StatusOK, q)
}

type rolesRequest struct {
	Roles []string `json:"roles"`
}

func (h *Handler) revalidate(w http.ResponseWriter, r *http.Request) {
	var req rolesRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	q, diff, err := h.svc.Revalidate(r.PathValue("id"), req.Roles)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"query": q, "diff": diff})
}

type editRequest struct {
	SQL string `json:"sql"`
}

func (h *Handler) editSQL(w http.ResponseWriter, r *http.Request) {
	var req editRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	q, diff, err := h.svc.EditSQL(r.PathValue("id"), req.SQL)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"query": q, "diff": diff})
}

type executeRequest struct {
	PlanID string `json:"planId"`
}

func (h *Handler) execute(w http.ResponseWriter, r *http.Request) {
	var req executeRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	snap, diff, err := h.svc.Execute(r.PathValue("id"), req.PlanID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"snapshot": snap, "diff": diff})
}

type schemaChangeRequest struct {
	DeprecatedColumn string `json:"deprecatedColumn"`
}

func (h *Handler) schemaChange(w http.ResponseWriter, r *http.Request) {
	var req schemaChangeRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	res, err := h.svc.ApplySchemaChange(req.DeprecatedColumn)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

type permissionChangeRequest struct {
	Field string   `json:"field"`
	Roles []string `json:"roles"`
}

func (h *Handler) permissionChange(w http.ResponseWriter, r *http.Request) {
	var req permissionChangeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := h.svc.ApplyPermissionChange(req.Field, req.Roles)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}
