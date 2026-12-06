// Package server 暴露按角色控制的 HTTP 接口：
// 查看并排变化、提交忽略/更新决策、投递复核 JSON。
package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"visualhintwatch/internal/hints"
	"visualhintwatch/internal/review"
)

// Server 持有提示存储与最近一次扫描报告。
type Server struct {
	Store  *hints.Store
	Report *review.ScanReport
	Mux    *http.ServeMux
}

// New 注册全部路由并返回可启动的 Server。
func New(store *hints.Store, report *review.ScanReport) *Server {
	s := &Server{Store: store, Report: report, Mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.Mux.HandleFunc("GET /api/health", s.handleHealth)
	s.Mux.HandleFunc("GET /api/changes", s.require(hints.RoleViewer, s.handleChanges))
	s.Mux.HandleFunc("GET /api/hints", s.require(hints.RoleViewer, s.handleListHints))
	s.Mux.HandleFunc("POST /api/hints/ignore", s.require(hints.RoleReviewer, s.handleIgnore))
	s.Mux.HandleFunc("POST /api/hints/update", s.require(hints.RoleReviewer, s.handleUpdate))
	s.Mux.HandleFunc("POST /api/export", s.require(hints.RoleViewer, s.handleExport))
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleChanges 并排返回每个区域的旧/新包围盒、距离信号与提示状态。
func (s *Server) handleChanges(w http.ResponseWriter, _ *http.Request) {
	hintByRegion := make(map[string]review.HintState)
	for _, h := range s.Store.Snapshot() {
		hintByRegion[h.RegionID] = h
	}

	views := make([]review.ChangeView, 0, len(s.Report.Regions))
	for _, r := range s.Report.Regions {
		view := review.ChangeView{
			RegionID:          r.RegionID,
			Name:              r.Name,
			Kind:              r.Kind,
			Changed:           r.Changed,
			BoxOld:            r.BoxOld,
			BoxNew:            r.BoxNew,
			Geometry:          r.Geometry,
			ColorNorm:         r.ColorNorm,
			StructureDistance: r.StructureDistance,
			PixelDiffRatio:    r.PixelDiffRatio,
		}
		if h, ok := hintByRegion[r.RegionID]; ok {
			view.HintID = h.ID
			view.HintTitle = h.Title
			view.HintStatus = h.Status
			view.OldDescription = h.Description
		}
		views = append(views, view)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"pageId":            s.Report.PageID,
		"baselineVersion":   s.Report.BaselineVersion,
		"updatedVersion":    s.Report.UpdatedVersion,
		"overallSimilarity": s.Report.OverallSimilarity,
		"note":              s.Report.Note,
		"changes":           views,
	})
}

func (s *Server) handleListHints(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"pageId": s.Report.PageID,
		"hints":  s.Store.Snapshot(),
	})
}

type ignorePayload struct {
	HintID string `json:"hintId"`
	Actor  string `json:"actor"`
	Reason string `json:"reason"`
}

func (s *Server) handleIgnore(w http.ResponseWriter, r *http.Request) {
	var p ignorePayload
	if err := decodeBody(r, &p); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	role := roleFromContext(r)
	decision, err := s.Store.Ignore(role, hints.IgnoreRequest{
		HintID: p.HintID,
		Actor:  defaultActor(p.Actor, role),
		Reason: p.Reason,
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"decision": decision, "hintStates": s.Store.Snapshot()})
}

type updatePayload struct {
	HintID         string `json:"hintId"`
	Actor          string `json:"actor"`
	NewDescription string `json:"newDescription"`
}

func (s *Server) handleUpdate(w http.ResponseWriter, r *http.Request) {
	var p updatePayload
	if err := decodeBody(r, &p); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	role := roleFromContext(r)
	decision, err := s.Store.Update(role, hints.UpdateRequest{
		HintID:         p.HintID,
		Actor:          defaultActor(p.Actor, role),
		NewDescription: p.NewDescription,
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"decision": decision, "hintStates": s.Store.Snapshot()})
}

type exportPayload struct {
	Path string `json:"path"`
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	var p exportPayload
	if err := decodeBody(r, &p); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(p.Path) == "" {
		writeError(w, http.StatusBadRequest, errEmptyPath)
		return
	}
	if err := s.Store.Export(roleFromContext(r), p.Path); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "exported", "path": p.Path})
}

func defaultActor(actor string, role hints.Role) string {
	if strings.TrimSpace(actor) != "" {
		return actor
	}
	return "demo-" + string(role)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func writeStoreError(w http.ResponseWriter, err error) {
	if err == hints.ErrForbidden {
		writeError(w, http.StatusForbidden, err)
		return
	}
	writeError(w, http.StatusBadRequest, err)
}

func decodeBody(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}
