package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"schemamatrix/internal/mockhistory"
	"schemamatrix/internal/model"
)

type Server struct {
	report  model.Report
	history *mockhistory.Source
}

func New(report model.Report, history *mockhistory.Source) *Server {
	return &Server{report: report, history: history}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /v1/report", s.reportHandler)
	mux.HandleFunc("GET /v1/compatibility", s.compatibility)
	mux.HandleFunc("GET /v1/compatibility/{version}", s.compatibilityVersion)
	mux.HandleFunc("GET /v1/failures", s.failures)
	mux.HandleFunc("GET /v1/gate", s.gate)
	mux.HandleFunc("GET /v1/mappings", s.mappings)
	mux.HandleFunc("GET /v1/history/{requestID}", s.historicalResponse)
	return mux
}

type compatibilityResponse struct {
	GeneratedAt time.Time             `json:"generated_at"`
	RunID       string                `json:"run_id"`
	Summary     model.Summary         `json:"summary"`
	Gate        model.Gate            `json:"gate"`
	Matrix      []model.MatrixVersion `json:"matrix"`
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"run_id":  s.report.RunID,
		"service": s.report.ServiceVersion,
	})
}

func (s *Server) reportHandler(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.report)
}

func (s *Server) compatibility(w http.ResponseWriter, r *http.Request) {
	rows := s.report.Matrix
	if version := strings.TrimSpace(r.URL.Query().Get("version")); version != "" {
		rows = filterVersions(rows, version, "")
	}
	writeJSON(w, http.StatusOK, compatibilityResponse{
		GeneratedAt: s.report.GeneratedAt,
		RunID:       s.report.RunID,
		Summary:     s.report.Summary,
		Gate:        s.report.Gate,
		Matrix:      rows,
	})
}

func (s *Server) compatibilityVersion(w http.ResponseWriter, r *http.Request) {
	version := r.PathValue("version")
	contract := strings.TrimSpace(r.URL.Query().Get("contract_version"))
	rows := filterVersions(s.report.Matrix, version, contract)
	switch len(rows) {
	case 0:
		writeError(w, http.StatusNotFound, "version_not_found", fmt.Sprintf("版本 %s 没有兼容观测", version))
	case 1:
		writeJSON(w, http.StatusOK, rows[0])
	default:
		writeError(w, http.StatusConflict, "ambiguous_version", "同一版本存在多个契约，请用 contract_version 过滤")
	}
}

func filterVersions(rows []model.MatrixVersion, version, contract string) []model.MatrixVersion {
	result := make([]model.MatrixVersion, 0)
	for _, row := range rows {
		if row.Version != version {
			continue
		}
		if contract != "" && row.ContractVersion != contract {
			continue
		}
		result = append(result, row)
	}
	return result
}

type failureReport struct {
	ClientID        string           `json:"client_id"`
	ClientVersion   string           `json:"client_version"`
	ContractVersion string           `json:"contract_version"`
	RiskLevel       string           `json:"risk_level"`
	Status          string           `json:"status"`
	RequestIDs      []string         `json:"request_ids"`
	IssueCounts     map[string]int   `json:"issue_counts"`
	Evidence        []model.Evidence `json:"evidence"`
}

type failuresResponse struct {
	RunID           string                 `json:"run_id"`
	FailedClients   []failureReport        `json:"failed_clients"`
	BlockingClients []model.BlockingClient `json:"blocking_clients"`
}

func (s *Server) failures(w http.ResponseWriter, _ *http.Request) {
	response := failuresResponse{
		RunID:           s.report.RunID,
		FailedClients:   make([]failureReport, 0),
		BlockingClients: s.report.Gate.BlockingClients,
	}
	for _, row := range s.report.Matrix {
		for _, client := range row.ClientReports {
			if client.Compatible {
				continue
			}
			failure := failureReport{
				ClientID:        client.ClientID,
				ClientVersion:   client.ClientVersion,
				ContractVersion: client.ContractVersion,
				RiskLevel:       client.RiskLevel,
				Status:          client.Status,
				RequestIDs:      client.RequestIDs,
				IssueCounts:     countIssueCodes(client.Issues),
				Evidence:        clientEvidence(client),
			}
			response.FailedClients = append(response.FailedClients, failure)
		}
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) gate(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.report.Gate)
}

func (s *Server) mappings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"run_id":          s.report.RunID,
		"mapping_version": s.report.MappingVersion,
		"field_mappings":  s.report.FieldMappings,
	})
}

func (s *Server) historicalResponse(w http.ResponseWriter, r *http.Request) {
	requestID := r.PathValue("requestID")
	response, ok := s.history.Replay(requestID)
	if !ok {
		writeError(w, http.StatusNotFound, "history_not_found", "本地 mock 没有该请求的历史响应")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Local-Mock-Recorded-At", response.RecordedAt.Format(time.RFC3339))
	w.Header().Set("X-Local-Mock-SHA256", response.SHA256)
	w.WriteHeader(response.Status)
	_, _ = w.Write(response.Body)
}

func countIssueCodes(issues []model.Issue) map[string]int {
	counts := make(map[string]int)
	for _, issue := range issues {
		counts[issue.Code]++
	}
	return counts
}

func clientEvidence(client model.ClientReport) []model.Evidence {
	seen := make(map[string]bool)
	evidence := make([]model.Evidence, 0)
	for _, item := range client.Cases {
		for _, ev := range item.Evidence {
			if seen[ev.ID] {
				continue
			}
			seen[ev.ID] = true
			evidence = append(evidence, ev)
		}
	}
	return evidence
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{
			"code":    code,
			"message": message,
		},
	})
}
