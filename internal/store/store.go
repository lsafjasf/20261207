// Package store 把版本、原图区域、人工校准、解释文本与分析报告
// 持久化为按版本绑定的 JSON 文件（临时文件 + rename 原子写，重启可重载）。
package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/lsafjasf/20261207/internal/chart"
)

const (
	fileVersions        = "versions.json"
	fileRegions         = "regions.json"
	fileCalibrations    = "calibrations.json"
	fileInterpretations = "interpretations.json"
	fileReports         = "reports.json"
)

// Store 是 JSON 文件持久化聚合。
type Store struct {
	mu  sync.Mutex
	dir string

	versions        []chart.ChartVersion
	regions         []chart.Region
	calibrations    []chart.Calibration
	interpretations []chart.Interpretation
	reports         []chart.AnalysisReport
}

// New 打开（必要时创建）数据目录并加载全部 JSON 集合。
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{dir: dir}
	if err := s.load(fileVersions, &s.versions); err != nil {
		return nil, err
	}
	if err := s.load(fileRegions, &s.regions); err != nil {
		return nil, err
	}
	if err := s.load(fileCalibrations, &s.calibrations); err != nil {
		return nil, err
	}
	if err := s.load(fileInterpretations, &s.interpretations); err != nil {
		return nil, err
	}
	if err := s.load(fileReports, &s.reports); err != nil {
		return nil, err
	}
	if s.versions == nil {
		s.versions = []chart.ChartVersion{}
	}
	if s.regions == nil {
		s.regions = []chart.Region{}
	}
	if s.calibrations == nil {
		s.calibrations = []chart.Calibration{}
	}
	if s.interpretations == nil {
		s.interpretations = []chart.Interpretation{}
	}
	if s.reports == nil {
		s.reports = []chart.AnalysisReport{}
	}
	return s, nil
}

func (s *Store) path(name string) string { return filepath.Join(s.dir, name) }

func (s *Store) load(name string, dst any) error {
	b, err := os.ReadFile(s.path(name))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(b) == 0 {
		return nil
	}
	return json.Unmarshal(b, dst)
}

// saveLocked 原子写入一个 JSON 集合（调用方持锁）。
func (s *Store) saveLocked(name string, v any) error {
	payload, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path(name + ".tmp")
	if err := os.WriteFile(tmp, payload, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path(name))
}

// Reset 清空全部集合并落盘（演示可重复执行）。
func (s *Store) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.versions = []chart.ChartVersion{}
	s.regions = []chart.Region{}
	s.calibrations = []chart.Calibration{}
	s.interpretations = []chart.Interpretation{}
	s.reports = []chart.AnalysisReport{}
	for name, v := range map[string]any{
		fileVersions: s.versions, fileRegions: s.regions, fileCalibrations: s.calibrations,
		fileInterpretations: s.interpretations, fileReports: s.reports,
	} {
		if err := s.saveLocked(name, v); err != nil {
			return err
		}
	}
	return nil
}

func upsert[T any](slice *[]T, item T, id func(T) string) {
	idv := id(item)
	for i := range *slice {
		if id((*slice)[i]) == idv {
			(*slice)[i] = item
			return
		}
	}
	*slice = append(*slice, item)
}
