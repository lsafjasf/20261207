package service_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/lsafjasf/20261207/internal/chart"
	"github.com/lsafjasf/20261207/internal/service"
)

func newTestService(t *testing.T) *service.Service {
	t.Helper()
	root := t.TempDir()
	svc, err := service.New(filepath.Join(root, "data"), filepath.Join(root, "shots"))
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	return svc
}

func TestServiceAnalyzeBarHighWithCalibrationAndCorrection(t *testing.T) {
	svc := newTestService(t)
	rep, v, err := svc.AnalyzeMock("bar-high")
	if err != nil {
		t.Fatal(err)
	}
	if v.ID != "cv-bar-quarterly-v1" || len(v.SHA256) != 64 {
		t.Fatalf("bad version: %+v", v)
	}
	if !rep.ExtractOK || rep.Summary.ConfHigh != 8 {
		t.Fatalf("unexpected report summary: %+v failures=%+v", rep.Summary, rep.Failures)
	}

	// 用提取到的端点刻度做人工校准。
	var py0, py100 int
	for _, tk := range rep.YAxis.Ticks {
		if tk.Value == 0 {
			py0 = tk.Pixel
		}
		if tk.Value == 100 {
			py100 = tk.Pixel
		}
	}
	cal, err := svc.SubmitAxisCalibration(service.AxisCalibrationRequest{
		VersionID: v.ID, Operator: "tester", Reason: "endpoints",
		Points: []chart.CalibPoint{{Pixel: py0, Value: 0}, {Pixel: py100, Value: 100}},
	})
	if err != nil || cal.Status != "active" {
		t.Fatalf("calibration failed: %+v err=%v", cal, err)
	}
	rep2, err := svc.AnalyzeVersion(v.ID)
	if err != nil || rep2.YAxis.MappingSource != "manual_calibration" {
		t.Fatalf("calibration not applied: %v source=%s", err, rep2.YAxis.MappingSource)
	}

	rid := "rd-" + v.ID + "-revenue-q1"
	corr, rep3, err := svc.CorrectReading(v.ID, rid, 62, "tester", "manual check")
	if err != nil || corr.Status != "active" {
		t.Fatalf("correction failed: %+v err=%v", corr, err)
	}
	r := findReadingInReport(rep3, rid)
	if r == nil || r.Status != chart.StatusManualCorrected || r.Estimate.Value != 62 {
		t.Fatalf("correction not applied to report: %+v", r)
	}

	interp, err := svc.CreateInterpretation(service.InterpretationRequest{VersionID: v.ID, Author: "tester"})
	if err != nil || interp.Status != "valid" || len(interp.Claims) != 8 {
		t.Fatalf("interpretation failed: %+v err=%v", interp, err)
	}
}

func TestServiceBrokenChartProducesBlockedReportAndFailureConclusion(t *testing.T) {
	svc := newTestService(t)
	rep, _, err := svc.AnalyzeMock("bar-broken")
	if err != nil {
		t.Fatal(err)
	}
	if rep.ExtractOK || rep.Summary.ReadingsBlocked != 8 {
		t.Fatalf("expected 8 blocked, summary=%+v", rep.Summary)
	}
	interp, err := svc.CreateInterpretation(service.InterpretationRequest{VersionID: "cv-bar-broken-v1"})
	if err != nil {
		t.Fatal(err)
	}
	if interp.Kind != "failure" || len(interp.Claims) != 0 {
		t.Fatalf("failure conclusion wrong: kind=%s claims=%d", interp.Kind, len(interp.Claims))
	}
}

func TestServiceReplaceVersionInvalidatesOldConclusion(t *testing.T) {
	svc := newTestService(t)
	v1, err := svc.RegisterMock("bar-high")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateInterpretation(service.InterpretationRequest{VersionID: v1.ID, Author: "a"}); err != nil {
		t.Fatal(err)
	}
	newV, invalidated, staleCals, err := svc.ReplaceChart("bar-v2")
	if err != nil {
		t.Fatal(err)
	}
	if newV.ID != "cv-bar-quarterly-v2" || len(invalidated) != 1 || invalidated[0].Status != "stale" {
		t.Fatalf("replace result wrong: new=%+v invalidated=%+v", newV, invalidated)
	}
	if len(staleCals) != 0 {
		t.Fatalf("no calibration existed yet, stale=%+v", staleCals)
	}
	v1Got, _ := svc.Store.GetVersion(v1.ID)
	if v1Got.Status != "superseded" {
		t.Fatalf("v1 status=%s", v1Got.Status)
	}
	// 旧版本拒绝写入新结论。
	_, err = svc.CreateInterpretation(service.InterpretationRequest{VersionID: v1.ID, Author: "b"})
	var conflict *service.ConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("expected ConflictError, got %v", err)
	}
	// 新版本可以生成结论并成为当前结论。
	c2, err := svc.CreateInterpretation(service.InterpretationRequest{VersionID: newV.ID, Author: "a"})
	if err != nil {
		t.Fatal(err)
	}
	cur := svc.Store.CurrentInterpretations("bar-quarterly")
	if len(cur) != 1 || cur[0].ID != c2.ID {
		t.Fatalf("current conclusions = %+v", cur)
	}
}

func TestServiceBadCalibrationRejected(t *testing.T) {
	svc := newTestService(t)
	v, err := svc.RegisterMock("bar-high")
	if err != nil {
		t.Fatal(err)
	}
	cal, err := svc.SubmitAxisCalibration(service.AxisCalibrationRequest{
		VersionID: v.ID, Operator: "t", Reason: "bad",
		Points: []chart.CalibPoint{{Pixel: 10, Value: 0}, {Pixel: 20, Value: 100}, {Pixel: 30, Value: 40}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if cal.Status != "rejected" || len(cal.Failures) != 1 {
		t.Fatalf("expected rejected with failure detail: %+v", cal)
	}
	if _, err := svc.SubmitAxisCalibration(service.AxisCalibrationRequest{
		VersionID: v.ID, Points: []chart.CalibPoint{{Pixel: 1, Value: 1}},
	}); !errors.Is(err, service.ErrBadCalibration) {
		t.Fatalf("expected ErrBadCalibration, got %v", err)
	}
}

func findReadingInReport(rep *chart.AnalysisReport, id string) *chart.Reading {
	for i := range rep.Readings {
		if rep.Readings[i].ID == id {
			return &rep.Readings[i]
		}
	}
	return nil
}
