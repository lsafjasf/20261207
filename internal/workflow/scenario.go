package workflow

import (
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/lsafjasf/20261207/internal/chart"
	"github.com/lsafjasf/20261207/internal/service"
)

var decimalRE = regexp.MustCompile(`[0-9]+\.[0-9]+`)

// scenario 保存一次完整演练的共享状态。
type scenario struct {
	rc      *recorder
	svc     *service.Service
	dataDir string
	outDir  string

	accuracy []AccuracyRow

	v1 chart.ChartVersion
	r1 *chart.AnalysisReport
	c1 *chart.Interpretation

	vLow chart.ChartVersion
	rLow *chart.AnalysisReport
	cLow *chart.Interpretation

	vLL chart.ChartVersion
	rLL *chart.AnalysisReport

	vB chart.ChartVersion
	rB *chart.AnalysisReport
	cB *chart.Interpretation

	vO chart.ChartVersion
	rO *chart.AnalysisReport
	cO *chart.Interpretation

	v2 chart.ChartVersion
	r2 *chart.AnalysisReport
	c2 *chart.Interpretation
}

// RunDemo 执行完整剧情并写出 artifacts/chart-read-report.json。
func RunDemo(dataDir, outDir string) (*Result, error) {
	if dataDir == "" {
		dataDir = "data"
	}
	if outDir == "" {
		outDir = "artifacts"
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	shotDir := filepath.Join(outDir, "screenshots")
	svc, err := service.New(dataDir, shotDir)
	if err != nil {
		return nil, err
	}
	if err := svc.Store.Reset(); err != nil {
		return nil, err
	}

	sc := &scenario{rc: &recorder{}, svc: svc, dataDir: dataDir, outDir: outDir}
	sc.run()

	art := sc.buildArtifact()
	artifactPath := filepath.Join(outDir, "chart-read-report.json")
	if err := writeJSONFile(artifactPath, art); err != nil {
		return nil, err
	}
	return &Result{
		Checks: sc.rc.checks, Artifact: art, DataDir: dataDir, OutDir: outDir,
		ArtifactPath: artifactPath, Svc: svc,
	}, nil
}

func (sc *scenario) run() {
	sc.stepBarHighBaseline()
	sc.stepCalibrationAndCorrection()
	sc.stepBaselineConclusion()
	sc.stepLineHighBaseline()
	sc.stepLowResolutionBar()
	sc.stepLowResolutionLine()
	sc.stepBrokenScreenshot()
	sc.stepOccludedPoint()
	sc.stepVersionReplacement()
	sc.stepReloadPersistence()
}

func (sc *scenario) check(name string, ok bool, detail string) {
	sc.rc.check(name, ok, detail)
}

func (sc *scenario) buildArtifact() Artifact {
	art := Artifact{
		GeneratedAt:     time.Now(),
		Checks:          append([]Check(nil), sc.rc.checks...),
		Versions:        sc.svc.Store.ListVersions(),
		Reports:         map[string]*chart.AnalysisReport{},
		Accuracy:        sc.accuracy,
		Calibrations:    sc.svc.Store.ListCalibrations(""),
		Interpretations: sc.svc.Store.ListInterpretations(""),
		DataDiscipline: map[string]any{
			"data_layer":       "mock 规格携带的 GroundTruth 源数据，仅用于 Accuracy 核对，不进入读数生成",
			"coordinate_layer": "PNG 像素提取的轴范围/刻度/图例/柱体/点位几何，见 reports[*].regions 与 readings[*].coordinate/point",
			"estimate_layer":   "坐标经映射与分辨率策略得到的 Estimate，含 value/raw_value/quantum/interval/confidence；坐标失败时 estimate=null",
			"invariants": []string{
				"低分辨率刻度强制按刻度粒度量化且置信度封顶 low，不输出小数精确值",
				"轴或点位坐标读取失败时 Estimate 为 nil 并携带失败详情，结论不得包含其数值",
				"截图换版后旧版本结论标记 stale，且拒绝在旧版本上写入新结论",
				"人工校准、原图区域、解释文本均按 version_id 持久化到 JSON 并可重载",
			},
		},
	}
	for _, rep := range sc.svc.Store.ListReports() {
		r := rep
		art.Reports[r.VersionID] = &r
	}
	for _, c := range sc.rc.checks {
		if c.OK {
			art.ChecksPassed++
		}
	}
	art.ChecksTotal = len(sc.rc.checks)
	return art
}

func writeJSONFile(path string, v any) error {
	payload, err := marshalIndent(v)
	if err != nil {
		return err
	}
	return os.WriteFile(path, payload, 0o644)
}
