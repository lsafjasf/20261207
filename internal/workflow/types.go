// Package workflow 编排完整演练剧情：注册 mock 截图 → 提取 → 读数 →
// 人工校准/修正 → 生成解释 → 低分辨率/失败/遮挡场景 → 换版失效 → 重载核对，
// 并把每一条不变量断言收集为 Check，供 cmd 与 go test 共同验证。
package workflow

import (
	"time"

	"github.com/lsafjasf/20261207/internal/chart"
	"github.com/lsafjasf/20261207/internal/mock"
	"github.com/lsafjasf/20261207/internal/service"
)

// Check 是一条不变量断言结果。
type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// AccuracyRow 把视觉读数与 mock 地面真值（Data 层）核对。
type AccuracyRow struct {
	VersionID   string  `json:"version_id"`
	ReadingID   string  `json:"reading_id"`
	Series      string  `json:"series"`
	Category    string  `json:"category"`
	Estimated   float64 `json:"estimated"`
	GroundTruth float64 `json:"ground_truth"`
	AbsError    float64 `json:"abs_error"`
	WithinTol   bool    `json:"within_tolerance"`
}

// Artifact 是写入 artifacts/chart-read-report.json 的完整剧情产物。
type Artifact struct {
	GeneratedAt     time.Time                        `json:"generated_at"`
	Checks          []Check                          `json:"checks"`
	ChecksPassed    int                              `json:"checks_passed"`
	ChecksTotal     int                              `json:"checks_total"`
	Versions        []chart.ChartVersion             `json:"versions"`
	Reports         map[string]*chart.AnalysisReport `json:"reports"`
	Accuracy        []AccuracyRow                    `json:"accuracy"`
	Calibrations    []chart.Calibration              `json:"calibrations"`
	Interpretations []chart.Interpretation           `json:"interpretations"`
	DataDiscipline  map[string]any                   `json:"data_coordinate_estimate_layers"`
}

// Result 是 RunDemo 的返回。
type Result struct {
	Checks       []Check
	Artifact     Artifact
	DataDir      string
	OutDir       string
	ArtifactPath string
	Svc          *service.Service
}

// AllPassed 返回全部断言是否通过。
func (r *Result) AllPassed() bool {
	for _, c := range r.Checks {
		if !c.OK {
			return false
		}
	}
	return true
}

type recorder struct {
	checks []Check
}

func (rc *recorder) check(name string, ok bool, detail string) bool {
	rc.checks = append(rc.checks, Check{Name: name, OK: ok, Detail: detail})
	return ok
}

func (rc *recorder) must(name string, err error, detail string) bool {
	if err != nil {
		return rc.check(name, false, detail+" | error: "+err.Error())
	}
	return rc.check(name, true, detail)
}

// reconcile 用 mock 规格的源数据核对报告中可用读数的误差。
func reconcile(rep *chart.AnalysisReport, spec mock.ChartSpec, tol float64, versionID string) []AccuracyRow {
	var rows []AccuracyRow
	for _, r := range rep.Readings {
		if r.Estimate == nil {
			continue
		}
		truth, ok := spec.GroundTruth(r.Series, r.Category)
		if !ok {
			continue
		}
		err := r.Estimate.Value - truth
		if err < 0 {
			err = -err
		}
		rows = append(rows, AccuracyRow{
			VersionID: versionID, ReadingID: r.ID, Series: r.Series, Category: r.Category,
			Estimated: r.Estimate.Value, GroundTruth: truth, AbsError: round2(err),
			WithinTol: err <= tol,
		})
	}
	return rows
}

func maxAbsError(rows []AccuracyRow) float64 {
	m := 0.0
	for _, r := range rows {
		if r.AbsError > m {
			m = r.AbsError
		}
	}
	return m
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}

func hasCode(fs []chart.Failure, code string) bool {
	for _, f := range fs {
		if f.Code == code {
			return true
		}
	}
	return false
}

func findReading(rep *chart.AnalysisReport, id string) *chart.Reading {
	for i := range rep.Readings {
		if rep.Readings[i].ID == id {
			return &rep.Readings[i]
		}
	}
	return nil
}
