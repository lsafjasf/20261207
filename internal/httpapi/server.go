// Package httpapi 提供图表读数服务的本地 JSON HTTP 接口（net/http + Go 1.24 路由）。
package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/lsafjasf/20261207/internal/service"
	"github.com/lsafjasf/20261207/internal/vision"
)

// Server 包装应用服务与路由。
type Server struct {
	svc *service.Service
	mux *http.ServeMux
}

// New 构建路由服务器。
func New(svc *service.Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.routes()
	return s
}

// Handler 返回根处理器（含访问日志中间件）。
func (s *Server) Handler() http.Handler {
	return logRequests(s.mux)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/charts", s.handleCharts)
	s.mux.HandleFunc("GET /api/versions", s.handleListVersions)
	s.mux.HandleFunc("GET /api/versions/{id}", s.handleGetVersion)
	s.mux.HandleFunc("POST /api/versions/register", s.handleRegister)
	s.mux.HandleFunc("POST /api/charts/{mockID}/analyze", s.handleAnalyzeMock)
	s.mux.HandleFunc("POST /api/versions/{id}/analyze", s.handleAnalyzeVersion)
	s.mux.HandleFunc("POST /api/charts/{chartID}/replace", s.handleReplace)
	s.mux.HandleFunc("GET /api/reports", s.handleListReports)
	s.mux.HandleFunc("GET /api/reports/{id}", s.handleGetReport)
	s.mux.HandleFunc("GET /api/regions", s.handleListRegions)
	s.mux.HandleFunc("POST /api/calibrations", s.handleCalibrate)
	s.mux.HandleFunc("POST /api/readings/correct", s.handleCorrectReading)
	s.mux.HandleFunc("POST /api/interpretations", s.handleCreateInterpretation)
	s.mux.HandleFunc("GET /api/interpretations", s.handleListInterpretations)
	s.mux.HandleFunc("GET /api/conclusions", s.handleConclusions)
	s.mux.HandleFunc("GET /", s.handleRoot)
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		writeError(w, http.StatusNotFound, "not found: "+r.URL.Path)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"service": "chartread",
		"name":    "图表截图读数与结论服务",
		"runtime": "go1.24-stdlib",
		"endpoints": []string{
			"GET /api/health", "GET /api/charts", "POST /api/charts/{mockID}/analyze",
			"POST /api/versions/register", "POST /api/versions/{id}/analyze",
			"POST /api/charts/{chartID}/replace", "POST /api/calibrations",
			"POST /api/readings/correct", "POST /api/interpretations",
			"GET /api/interpretations", "GET /api/conclusions",
			"GET /api/reports", "GET /api/regions?version_id=",
		},
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "service": "chartread"})
}

func (s *Server) handleCharts(w http.ResponseWriter, r *http.Request) {
	type seriesDTO struct {
		Name     string    `json:"name"`
		ColorHex string    `json:"color_hex"`
		Values   []float64 `json:"ground_truth_values"`
	}
	type chartDTO struct {
		ID         string      `json:"mock_id"`
		ChartID    string      `json:"chart_id"`
		Version    string      `json:"version"`
		Kind       string      `json:"kind"`
		Title      string      `json:"title"`
		Width      int         `json:"width"`
		Height     int         `json:"height"`
		LowRes     bool        `json:"low_resolution"`
		Broken     bool        `json:"broken_crop"`
		Categories []string    `json:"categories"`
		YTicks     []float64   `json:"y_ticks"`
		Series     []seriesDTO `json:"series"`
		Note       string      `json:"note"`
	}
	charts := s.svc.MockCharts()
	out := make([]chartDTO, 0, len(charts))
	for _, c := range charts {
		dto := chartDTO{
			ID: c.ID, ChartID: c.ChartID, Version: c.Version, Kind: c.Kind, Title: c.Title,
			Width: c.Width, Height: c.Height, LowRes: c.LowRes, Broken: c.Broken,
			Categories: c.Categories, YTicks: c.YTicks, Note: c.Note,
		}
		for _, ser := range c.Series {
			dto.Series = append(dto.Series, seriesDTO{
				Name: ser.Name, ColorHex: vision.Hex(ser.Color), Values: ser.Values,
			})
		}
		out = append(out, dto)
	}
	writeJSON(w, http.StatusOK, map[string]any{"charts": out})
}

func (s *Server) handleListVersions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"versions": s.svc.Store.ListVersions()})
}

func (s *Server) handleGetVersion(w http.ResponseWriter, r *http.Request) {
	v, ok := s.svc.Store.GetVersion(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "version not found")
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MockID string `json:"mock_id"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	v, err := s.svc.RegisterMock(strings.TrimSpace(req.MockID))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		slog.Debug("http request", "method", r.Method, "path", r.URL.Path)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return false
	}
	return true
}

func writeServiceError(w http.ResponseWriter, err error) {
	var conflict *service.ConflictError
	switch {
	case errors.As(err, &conflict):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, service.ErrVersionNotFound), errors.Is(err, service.ErrReadingNotFound),
		errors.Is(err, service.ErrUnknownMock), errors.Is(err, service.ErrBadCalibration):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		slog.Error("service error", "err", err)
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}
