package memoryexport

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
)

type Handler struct {
	service *Service
	mux     *http.ServeMux
}

func NewHandler(service *Service) http.Handler {
	if service == nil {
		service = NewService()
	}
	handler := &Handler{service: service, mux: http.NewServeMux()}
	handler.routes()
	return handler
}

func (h *Handler) routes() {
	h.mux.HandleFunc("GET /healthz", h.health)
	h.mux.HandleFunc("POST /v1/exports", h.createExport)
	h.mux.HandleFunc("GET /v1/exports/{id}", h.downloadExport)
	h.mux.HandleFunc("GET /v1/exports/{id}/manifest", h.exportManifest)
	h.mux.HandleFunc("POST /v1/imports", h.createImport)
	h.mux.HandleFunc("GET /v1/imports/{id}", h.getImport)
	h.mux.HandleFunc("GET /v1/imports/{id}/conflicts", h.listConflicts)
	h.mux.HandleFunc("GET /v1/imports/{id}/conflicts/{conflictID}", h.getConflict)
	h.mux.HandleFunc("POST /v1/imports/{id}/conflicts/{conflictID}/resolve", h.resolveConflict)
	h.mux.HandleFunc("POST /v1/mock/seed", h.seedMock)
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	h.mux.ServeHTTP(w, r)
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "memoryexport", "time": time.Now().UTC()})
}

func (h *Handler) createExport(w http.ResponseWriter, r *http.Request) {
	var request ExportRequest
	if err := decodeJSONBody(w, r, &request, 1<<20); err != nil {
		writeAPIError(w, err)
		return
	}
	artifact, err := h.service.Export(request)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"package_id":   artifact.ID,
		"download_url": "/v1/exports/" + artifact.ID,
		"manifest":     artifact.Manifest,
	})
}

func (h *Handler) downloadExport(w http.ResponseWriter, r *http.Request) {
	artifact, err := h.service.GetExport(r.PathValue("id"))
	if err != nil {
		writeAPIError(w, err)
		return
	}
	if tenant := strings.TrimSpace(r.Header.Get("X-Tenant-ID")); tenant != "" && tenant != artifact.Manifest.TenantID {
		writeAPIError(w, apiError("tenant_mismatch", "export package belongs to another tenant", 403))
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.zip"`, artifact.ID))
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(artifact.Archive)
}

func (h *Handler) exportManifest(w http.ResponseWriter, r *http.Request) {
	artifact, err := h.service.GetExport(r.PathValue("id"))
	if err != nil {
		writeAPIError(w, err)
		return
	}
	if tenant := strings.TrimSpace(r.Header.Get("X-Tenant-ID")); tenant != "" && tenant != artifact.Manifest.TenantID {
		writeAPIError(w, apiError("tenant_mismatch", "export package belongs to another tenant", 403))
		return
	}
	writeJSON(w, http.StatusOK, artifact.Manifest)
}

type importJSONRequest struct {
	TenantID      string         `json:"tenant_id"`
	ActorID       string         `json:"actor_id"`
	Role          Role           `json:"role"`
	Purpose       string         `json:"purpose"`
	Resources     []ResourceKind `json:"resources,omitempty"`
	MemoryScopes  []Scope        `json:"memory_scopes,omitempty"`
	PackageBase64 string         `json:"package_base64"`
}

func (h *Handler) createImport(w http.ResponseWriter, r *http.Request) {
	request, err := readImportRequest(w, r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	job, importErr := h.service.Import(request)
	if job == nil {
		writeAPIError(w, importErr)
		return
	}
	status := http.StatusCreated
	switch job.Status {
	case ImportStatusPendingReview:
		status = http.StatusAccepted
	case ImportStatusFailed:
		status = http.StatusUnprocessableEntity
	}
	if importErr != nil && status == http.StatusCreated {
		status = http.StatusBadRequest
	}
	writeJSON(w, status, map[string]any{"job": job, "error": errorBody(importErr)})
}

func readImportRequest(w http.ResponseWriter, r *http.Request) (ImportRequest, error) {
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	switch contentType {
	case "application/json", "":
		var body importJSONRequest
		// Base64 expands the 32 MiB ZIP limit by roughly 4/3.
		if err := decodeJSONBody(w, r, &body, int64(base64.StdEncoding.EncodedLen(maxPackageBytes)+(1<<10))); err != nil {
			return ImportRequest{}, err
		}
		payload, err := base64.StdEncoding.DecodeString(body.PackageBase64)
		if err != nil {
			payload, err = base64.RawStdEncoding.DecodeString(body.PackageBase64)
		}
		if err != nil || len(payload) == 0 {
			return ImportRequest{}, apiError("package_base64_invalid", "package_base64 must contain a base64 ZIP archive", 400)
		}
		return ImportRequest{
			TenantID: body.TenantID, ActorID: body.ActorID, Role: body.Role, Purpose: body.Purpose,
			Resources: body.Resources, MemoryScopes: body.MemoryScopes, PackageBytes: payload,
		}, nil
	case "application/zip", "application/octet-stream":
		payload, err := readLimited(r.Body, maxPackageBytes+1)
		if err != nil {
			return ImportRequest{}, apiError("package_invalid", "cannot read import package", 400)
		}
		if len(payload) > maxPackageBytes {
			return ImportRequest{}, apiError("package_too_large", "import package exceeds 32 MiB limit", 413)
		}
		query := r.URL.Query()
		return ImportRequest{
			TenantID: query.Get("tenant_id"), ActorID: query.Get("actor_id"), Role: Role(query.Get("role")),
			Purpose: query.Get("purpose"), Resources: parseResources(query["resources"]),
			MemoryScopes: parseScopes(query["memory_scopes"]), PackageBytes: payload,
		}, nil
	case "multipart/form-data":
		if err := r.ParseMultipartForm(maxPackageBytes); err != nil {
			return ImportRequest{}, apiError("package_invalid", "cannot parse multipart import request", 400)
		}
		file, _, err := r.FormFile("package")
		if err != nil {
			return ImportRequest{}, apiError("package_missing", "multipart field package is required", 400)
		}
		defer file.Close()
		payload, err := io.ReadAll(io.LimitReader(file, maxPackageBytes+1))
		if err != nil || len(payload) > maxPackageBytes {
			return ImportRequest{}, apiError("package_too_large", "import package cannot be read or exceeds 32 MiB limit", 413)
		}
		return ImportRequest{
			TenantID: r.FormValue("tenant_id"), ActorID: r.FormValue("actor_id"), Role: Role(r.FormValue("role")),
			Purpose: r.FormValue("purpose"), Resources: parseResources(r.Form["resources"]),
			MemoryScopes: parseScopes(r.Form["memory_scopes"]), PackageBytes: payload,
		}, nil
	default:
		return ImportRequest{}, apiError("content_type_unsupported", "use application/json, application/zip or multipart/form-data", 415)
	}
}

func (h *Handler) getImport(w http.ResponseWriter, r *http.Request) {
	job, err := h.service.GetImport(r.PathValue("id"))
	if err != nil {
		writeAPIError(w, err)
		return
	}
	if err := checkTenantHeader(r, job.TenantID); err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (h *Handler) listConflicts(w http.ResponseWriter, r *http.Request) {
	job, err := h.service.GetImport(r.PathValue("id"))
	if err != nil {
		writeAPIError(w, err)
		return
	}
	if err := checkTenantHeader(r, job.TenantID); err != nil {
		writeAPIError(w, err)
		return
	}
	conflicts, err := h.service.ListConflicts(r.PathValue("id"))
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conflicts": conflicts, "count": len(conflicts)})
}

func (h *Handler) getConflict(w http.ResponseWriter, r *http.Request) {
	conflict, ok := h.service.store.GetConflict(r.PathValue("conflictID"))
	if !ok || conflict.ImportID != r.PathValue("id") {
		writeAPIError(w, apiError("conflict_not_found", "import conflict not found", 404))
		return
	}
	if err := checkTenantHeader(r, conflict.TenantID); err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, conflict)
}

func (h *Handler) resolveConflict(w http.ResponseWriter, r *http.Request) {
	var request ResolveConflictRequest
	if err := decodeJSONBody(w, r, &request, 1<<20); err != nil {
		writeAPIError(w, err)
		return
	}
	result, err := h.service.ResolveConflict(r.PathValue("id"), r.PathValue("conflictID"), request)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) seedMock(w http.ResponseWriter, r *http.Request) {
	var request struct {
		TenantID string `json:"tenant_id"`
	}
	if r.ContentLength > 0 {
		if err := decodeJSONBody(w, r, &request, 1<<20); err != nil {
			writeAPIError(w, err)
			return
		}
	}
	if err := h.service.SeedMock(request.TenantID); err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"seeded": true, "tenant_id": firstNonEmpty(request.TenantID, MockTenantID), "purpose": MockPurpose,
	})
}

type apiErrorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeAPIError(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	status := http.StatusInternalServerError
	body := apiErrorResponse{Code: "internal_error", Message: "internal server error"}
	var typed *APIError
	if errors.As(err, &typed) {
		status = typed.Status
		if status == 0 {
			status = http.StatusBadRequest
		}
		body.Code = typed.Code
		body.Message = typed.Message
	}
	writeJSON(w, status, map[string]any{"error": body})
}

func errorBody(err error) *apiErrorResponse {
	if err == nil {
		return nil
	}
	var typed *APIError
	if errors.As(err, &typed) {
		return &apiErrorResponse{Code: typed.Code, Message: typed.Message}
	}
	return &apiErrorResponse{Code: "internal_error", Message: "internal server error"}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, target any, limit int64) error {
	if r.Body == nil {
		return apiError("body_required", "request body is required", 400)
	}
	defer r.Body.Close()
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return apiError("json_invalid", "request body is not valid JSON for this endpoint", 400)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return apiError("json_invalid", "request body must contain exactly one JSON value", 400)
	}
	return nil
}

func readLimited(reader io.Reader, limit int64) ([]byte, error) {
	payload, err := io.ReadAll(io.LimitReader(reader, limit))
	if err != nil {
		return nil, err
	}
	return payload, nil
}

func parseResources(values []string) []ResourceKind {
	var resources []ResourceKind
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			if part = strings.TrimSpace(part); part != "" {
				resources = append(resources, ResourceKind(part))
			}
		}
	}
	return resources
}

func parseScopes(values []string) []Scope {
	var scopes []Scope
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			if part = strings.TrimSpace(part); part != "" {
				scopes = append(scopes, Scope(part))
			}
		}
	}
	return scopes
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func checkTenantHeader(r *http.Request, tenantID string) error {
	headerTenant := strings.TrimSpace(r.Header.Get("X-Tenant-ID"))
	if headerTenant != "" && headerTenant != tenantID {
		return apiError("tenant_mismatch", "request tenant does not match stored resource", 403)
	}
	return nil
}
