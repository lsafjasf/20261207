package httpapi

import (
	"encoding/json"
	"net/http"

	"deckflow/internal/domain"
	"deckflow/internal/service"
)

// Handler 持有业务服务并注册标准库路由。
type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

// Routes 用 Go 1.22+ ServeMux 的方法与 {id} 模式注册全部接口。
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("GET /api/workflow", h.getWorkflow)
	mux.HandleFunc("POST /api/workflow/advance", h.advanceWorkflow)

	mux.HandleFunc("POST /api/documents", h.ingestDocument)
	mux.HandleFunc("GET /api/documents", h.listDocuments)
	mux.HandleFunc("POST /api/documents/{id}/versions", h.updateDocument)
	mux.HandleFunc("GET /api/versions/{id}", h.getVersion)

	mux.HandleFunc("POST /api/evidence", h.createEvidence)
	mux.HandleFunc("GET /api/evidence", h.listEvidence)
	mux.HandleFunc("DELETE /api/evidence/{id}", h.deleteEvidence)

	mux.HandleFunc("POST /api/slides", h.createSlide)
	mux.HandleFunc("GET /api/slides", h.listSlides)
	mux.HandleFunc("GET /api/slides/{id}", h.getSlide)
	mux.HandleFunc("PATCH /api/slides/{id}", h.updateSlide)
	mux.HandleFunc("POST /api/slides/{id}/confirm", h.confirmSlide)
	mux.HandleFunc("POST /api/slides/{id}/reopen", h.reopenSlide)
	mux.HandleFunc("GET /api/slides/{id}/trace", h.traceSlide)
	mux.HandleFunc("GET /api/slides/{id}/candidates", h.listCandidates)
	mux.HandleFunc("POST /api/slides/{id}/candidates", h.generateCandidates)

	mux.HandleFunc("POST /api/claims", h.createClaim)
	mux.HandleFunc("POST /api/claims/{id}/rebind", h.rebindClaim)
	mux.HandleFunc("POST /api/candidates/{id}/handle", h.handleCandidate)

	mux.HandleFunc("POST /api/deliveries/citations", h.deliverCitations)
	mux.HandleFunc("POST /api/deliveries/rewrites", h.deliverRewrites)
	mux.HandleFunc("POST /api/deliveries/snapshot", h.deliverSnapshot)
	mux.HandleFunc("GET /api/deliveries", h.listDeliveries)
	mux.HandleFunc("GET /api/audit", h.listAudit)

	return mux
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// callerFrom 从请求头解析调用方身份与角色。
func callerFrom(r *http.Request) *service.Caller {
	name := r.Header.Get("X-Caller")
	role := domain.Role(r.Header.Get("X-Role"))
	return &service.Caller{Name: name, Role: role}
}

func decode(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

func badJSON(err error) *service.APIError {
	return service.NewBadRequest("invalid_json", "request body could not be parsed: "+err.Error())
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if body == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(body)
}

// writeError 把业务 APIError 映射为对应 HTTP 状态码。
func writeError(w http.ResponseWriter, err error) {
	if apiErr, ok := err.(*service.APIError); ok {
		writeJSON(w, apiErr.Status, map[string]string{
			"code":    apiErr.Code,
			"message": apiErr.Message,
		})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{
		"code":    "internal",
		"message": err.Error(),
	})
}
