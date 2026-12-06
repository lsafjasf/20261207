// Package service 是图表截图读数服务的应用层：串联 mock 截图、像素提取、
// 读数策略、人工校准、结论生成与版本化 JSON 持久化。
package service

import (
	"errors"
	"fmt"
	"math"
	"os"
	"time"

	"github.com/lsafjasf/20261207/internal/chart"
	"github.com/lsafjasf/20261207/internal/conclude"
	"github.com/lsafjasf/20261207/internal/extract"
	"github.com/lsafjasf/20261207/internal/mock"
	"github.com/lsafjasf/20261207/internal/read"
	"github.com/lsafjasf/20261207/internal/store"
	"github.com/lsafjasf/20261207/internal/vision"
)

// MaxCalibrationResidual 是人工轴校准点允许的最大拟合残差（数值单位）。
const MaxCalibrationResidual = 2.0

var (
	ErrVersionNotFound  = errors.New("chart version not found")
	ErrReadingNotFound  = errors.New("reading not found in latest report")
	ErrUnknownMock      = errors.New("unknown mock chart id")
	ErrBadCalibration   = errors.New("calibration requires at least two distinct pixel points")
	ErrVersionNotActive = errors.New("screenshot version is superseded; old conclusions are invalid")
)

// ConflictError 表示版本已换版等 409 类业务冲突。
type ConflictError struct{ Err error }

func (e *ConflictError) Error() string { return e.Err.Error() }
func (e *ConflictError) Unwrap() error { return e.Err }

// Service 是应用服务。
type Service struct {
	Store   *store.Store
	Mock    *mock.Registry
	ShotDir string
}

// New 创建服务并打开数据目录。
func New(dataDir, shotDir string) (*Service, error) {
	st, err := store.New(dataDir)
	if err != nil {
		return nil, err
	}
	return &Service{Store: st, Mock: mock.NewRegistry(), ShotDir: shotDir}, nil
}

// MockCharts 返回本地 mock 承载的全部图表规格（柱状 + 折线）。
func (s *Service) MockCharts() []mock.ChartSpec {
	var out []mock.ChartSpec
	for _, id := range s.Mock.IDs() {
		sp, _ := s.Mock.Get(id)
		out = append(out, sp)
	}
	return out
}

// RegisterMock 渲染 mock 截图到截图目录并登记为一个截图版本（按 图表ID+版本 幂等）。
func (s *Service) RegisterMock(mockID string) (chart.ChartVersion, error) {
	if _, ok := s.Mock.Get(mockID); !ok {
		return chart.ChartVersion{}, fmt.Errorf("%w: %s", ErrUnknownMock, mockID)
	}
	res, err := s.Mock.WriteScreenshot(mockID, s.ShotDir)
	if err != nil {
		return chart.ChartVersion{}, err
	}
	spec := res.Spec
	vid := fmt.Sprintf("cv-%s-%s", spec.ChartID, spec.Version)
	if existing, ok := s.Store.GetVersion(vid); ok {
		existing.SHA256 = res.SHA256
		existing.Width = res.Width
		existing.Height = res.Height
		existing.ImagePath = res.ImagePath
		if err := s.Store.PutVersion(existing); err != nil {
			return chart.ChartVersion{}, err
		}
		return existing, nil
	}
	v := chart.ChartVersion{
		ID: vid, ChartID: spec.ChartID, Version: spec.Version, Kind: spec.Kind,
		Title: spec.Title, MockID: mockID, ImagePath: res.ImagePath, SHA256: res.SHA256,
		Width: res.Width, Height: res.Height, Status: "active", Note: spec.Note,
		CreatedAt: time.Now(),
	}
	if prev, ok := s.Store.ActiveVersion(spec.ChartID); ok {
		v.ParentID = prev.ID
	}
	if err := s.Store.PutVersion(v); err != nil {
		return chart.ChartVersion{}, err
	}
	return v, nil
}

// AnalyzeMock 登记（如需）并分析一个 mock 图表。
func (s *Service) AnalyzeMock(mockID string) (*chart.AnalysisReport, chart.ChartVersion, error) {
	v, err := s.RegisterMock(mockID)
	if err != nil {
		return nil, chart.ChartVersion{}, err
	}
	rep, err := s.AnalyzeVersion(v.ID)
	return rep, v, err
}

// AnalyzeVersion 读取版本截图，执行提取→读数→持久化区域与报告。
func (s *Service) AnalyzeVersion(versionID string) (*chart.AnalysisReport, error) {
	v, ok := s.Store.GetVersion(versionID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrVersionNotFound, versionID)
	}
	spec, ok := s.Mock.Get(v.MockID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknownMock, v.MockID)
	}
	f, err := os.Open(v.ImagePath)
	if err != nil {
		return nil, fmt.Errorf("open screenshot %s: %w", v.ImagePath, err)
	}
	img, err := vision.DecodePNG(f)
	f.Close()
	if err != nil {
		return nil, fmt.Errorf("decode screenshot: %w", err)
	}
	ex := extract.Extract(img)

	series := make([]read.ExpectedSeries, 0, len(spec.Series))
	for _, ser := range spec.Series {
		series = append(series, read.ExpectedSeries{Name: ser.Name, ColorHex: vision.Hex(ser.Color)})
	}
	opts := read.Options{
		VersionID: versionID, ChartID: v.ChartID, Kind: spec.Kind, Title: v.Title,
		Series: series, Categories: append([]string(nil), spec.Categories...),
		Calibration: s.Store.ActiveAxisCalibration(versionID),
		Corrections: s.Store.ActiveCorrections(versionID),
		Now:         time.Now(),
	}
	rep := read.BuildReport(ex, opts)
	if err := s.Store.SaveRegions(versionID, rep.Regions); err != nil {
		return nil, err
	}
	if err := s.Store.PutReport(*rep); err != nil {
		return nil, err
	}
	return rep, nil
}

// AxisCalibrationRequest 是人工轴校准请求。
type AxisCalibrationRequest struct {
	VersionID string             `json:"version_id"`
	Axis      string             `json:"axis"`
	Operator  string             `json:"operator"`
	Reason    string             `json:"reason"`
	Points    []chart.CalibPoint `json:"points"`
}

// SubmitAxisCalibration 拟合并保存人工轴校准；点不共线时记录 rejected 与失败详情。
func (s *Service) SubmitAxisCalibration(req AxisCalibrationRequest) (*chart.Calibration, error) {
	v, ok := s.Store.GetVersion(req.VersionID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrVersionNotFound, req.VersionID)
	}
	if len(req.Points) < 2 {
		return nil, ErrBadCalibration
	}
	axis := req.Axis
	if axis == "" {
		axis = "y"
	}
	slope, intercept, resid, err := FitLinearPoints(req.Points)
	if err != nil {
		return nil, err
	}
	existing := s.Store.ListCalibrations(req.VersionID)
	axisCount := 0
	for _, c := range existing {
		if c.Kind == "axis" {
			axisCount++
		}
	}
	cal := chart.Calibration{
		ID:          fmt.Sprintf("cal-%s-axis-%d", v.ID, axisCount+1),
		VersionID:   v.ID,
		Kind:        "axis",
		Axis:        axis,
		Operator:    req.Operator,
		Reason:      req.Reason,
		Points:      append([]chart.CalibPoint(nil), req.Points...),
		Slope:       slope,
		Intercept:   intercept,
		ResidualMax: resid,
		CreatedAt:   time.Now(),
	}
	if resid > MaxCalibrationResidual {
		cal.Status = "rejected"
		cal.Failures = []chart.Failure{{
			Code: "calibration_points_non_collinear", Stage: "calibrate",
			Message: "人工校准点拟合残差过大，校准被拒绝，分析仍使用 OCR 刻度映射",
			Detail:  fmt.Sprintf("residualMax=%.2f units threshold=%.1f points=%d", resid, MaxCalibrationResidual, len(req.Points)),
		}}
	} else {
		cal.Status = "active"
	}
	if err := s.Store.PutCalibration(cal); err != nil {
		return nil, err
	}
	return &cal, nil
}

// CorrectReading 对一条读数提交人工修正并重新分析该版本。
func (s *Service) CorrectReading(versionID, readingID string, value float64, operator, reason string) (*chart.Calibration, *chart.AnalysisReport, error) {
	if _, ok := s.Store.GetVersion(versionID); !ok {
		return nil, nil, fmt.Errorf("%w: %s", ErrVersionNotFound, versionID)
	}
	rep, ok := s.Store.GetReport("rpt-" + versionID)
	if !ok {
		r, err := s.AnalyzeVersion(versionID)
		if err != nil {
			return nil, nil, err
		}
		rep = *r
	}
	var target *chart.Reading
	for i := range rep.Readings {
		if rep.Readings[i].ID == readingID {
			target = &rep.Readings[i]
			break
		}
	}
	if target == nil {
		return nil, nil, fmt.Errorf("%w: %s", ErrReadingNotFound, readingID)
	}
	original := 0.0
	if target.Estimate != nil {
		original = target.Estimate.Value
	}
	cal := chart.Calibration{
		ID:        "corr-" + readingID,
		VersionID: versionID,
		Kind:      "reading_correction",
		Operator:  operator,
		Reason:    reason,
		ReadingID: readingID,
		Original:  original,
		Corrected: value,
		Status:    "active",
		CreatedAt: time.Now(),
	}
	if err := s.Store.PutCalibration(cal); err != nil {
		return nil, nil, err
	}
	newRep, err := s.AnalyzeVersion(versionID)
	if err != nil {
		return nil, nil, err
	}
	return &cal, newRep, nil
}

// InterpretationRequest 是保存解释文本的请求；Text 为空时由报告自动生成。
type InterpretationRequest struct {
	VersionID string `json:"version_id"`
	Author    string `json:"author"`
	Text      string `json:"text"`
}

// CreateInterpretation 基于最新报告生成（或保存人工文本）绑定版本的结论。
// 旧版本（已被换版取代）拒绝写入，保证旧结论不会被刷新为当前结论。
func (s *Service) CreateInterpretation(req InterpretationRequest) (*chart.Interpretation, error) {
	v, ok := s.Store.GetVersion(req.VersionID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrVersionNotFound, req.VersionID)
	}
	if v.Status != "active" {
		return nil, &ConflictError{Err: fmt.Errorf("%w: %s status=%s", ErrVersionNotActive, v.ID, v.Status)}
	}
	rep, err := s.AnalyzeVersion(v.ID)
	if err != nil {
		return nil, err
	}
	author := req.Author
	if author == "" {
		author = "chartread-service"
	}
	now := time.Now()
	interp := conclude.Build(rep, conclude.Meta{
		ChartID: v.ChartID, VersionID: v.ID, Title: v.Title, SHA256: v.SHA256, Author: author,
	}, now)
	if req.Text != "" {
		interp.Text = req.Text
		interp.Kind = "manual"
	}
	if existing, ok := s.Store.GetInterpretation(interp.ID); ok {
		interp.Revision = existing.Revision + 1
		interp.CreatedAt = existing.CreatedAt
	} else {
		interp.Revision = 1
	}
	if err := s.Store.PutInterpretation(interp); err != nil {
		return nil, err
	}
	return &interp, nil
}

// ReplaceChart 登记同一逻辑图表的新截图版本，旧版本 superseded、
// 旧人工校准 stale、旧解释结论全部 invalidated（旧结论失效）。
func (s *Service) ReplaceChart(newMockID string) (chart.ChartVersion, []chart.Interpretation, []chart.Calibration, error) {
	newV, err := s.RegisterMock(newMockID)
	if err != nil {
		return chart.ChartVersion{}, nil, nil, err
	}
	// 把同一逻辑图表下除新版本外的 active 版本全部置为 superseded。
	changed, err := s.Store.SupersedeChartVersions(newV.ChartID, newV.ID)
	if err != nil {
		return newV, nil, nil, err
	}
	var staleCals []chart.Calibration
	var oldIDs []string
	for _, old := range changed {
		oldIDs = append(oldIDs, old.ID)
		cs, err := s.Store.MarkCalibrationsStale(old.ID)
		if err != nil {
			return newV, nil, staleCals, err
		}
		staleCals = append(staleCals, cs...)
	}
	reason := fmt.Sprintf("截图换版为 %s（sha256:%s），旧版本读数与结论自动失效", newV.ID, truncateSHA(newV.SHA256))
	invalidated, err := s.Store.InvalidateInterpretationsByVersions(oldIDs, reason, time.Now())
	if err != nil {
		return newV, nil, staleCals, err
	}
	return newV, invalidated, staleCals, nil
}

// FitLinearPoints 对 (像素, 数值) 点做最小二乘拟合。
func FitLinearPoints(points []chart.CalibPoint) (slope, intercept, residMax float64, err error) {
	n := float64(len(points))
	var sx, sy, sxx, sxy float64
	distinct := map[int]bool{}
	for _, p := range points {
		distinct[p.Pixel] = true
		sx += float64(p.Pixel)
		sy += p.Value
		sxx += float64(p.Pixel) * float64(p.Pixel)
		sxy += float64(p.Pixel) * p.Value
	}
	if len(distinct) < 2 {
		return 0, 0, 0, ErrBadCalibration
	}
	denom := n*sxx - sx*sx
	if denom == 0 {
		return 0, 0, 0, ErrBadCalibration
	}
	slope = (n*sxy - sx*sy) / denom
	intercept = (sy - slope*sx) / n
	for _, p := range points {
		r := p.Value - (slope*float64(p.Pixel) + intercept)
		if math.Abs(r) > residMax {
			residMax = math.Abs(r)
		}
	}
	return slope, intercept, residMax, nil
}

func truncateSHA(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}
