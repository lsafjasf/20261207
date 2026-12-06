package store

import (
	"time"

	"github.com/lsafjasf/20261207/internal/chart"
)

// PutCalibration 按 ID 插入或更新人工校准/修正记录。
func (s *Store) PutCalibration(c chart.Calibration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	upsert(&s.calibrations, c, func(x chart.Calibration) string { return x.ID })
	return s.saveLocked(fileCalibrations, s.calibrations)
}

// ListCalibrations 返回某版本的全部校准记录。
func (s *Store) ListCalibrations(versionID string) []chart.Calibration {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []chart.Calibration
	for _, c := range s.calibrations {
		if versionID == "" || c.VersionID == versionID {
			out = append(out, c)
		}
	}
	return out
}

// ActiveAxisCalibration 返回某版本最新一条生效的 y 轴人工校准。
func (s *Store) ActiveAxisCalibration(versionID string) *chart.Calibration {
	s.mu.Lock()
	defer s.mu.Unlock()
	var found *chart.Calibration
	for i := range s.calibrations {
		c := &s.calibrations[i]
		if c.VersionID == versionID && c.Kind == "axis" && c.Status == "active" {
			found = c
		}
	}
	if found == nil {
		return nil
	}
	cp := *found
	return &cp
}

// ActiveCorrections 返回某版本全部生效的读数人工修正。
func (s *Store) ActiveCorrections(versionID string) []chart.Calibration {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []chart.Calibration
	for _, c := range s.calibrations {
		if c.VersionID == versionID && c.Kind == "reading_correction" && c.Status == "active" {
			out = append(out, c)
		}
	}
	return out
}

// PutInterpretation 按 ID 插入或更新解释文本（结论）。
func (s *Store) PutInterpretation(i chart.Interpretation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	upsert(&s.interpretations, i, func(x chart.Interpretation) string { return x.ID })
	return s.saveLocked(fileInterpretations, s.interpretations)
}

// GetInterpretation 按 ID 取解释。
func (s *Store) GetInterpretation(id string) (chart.Interpretation, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, i := range s.interpretations {
		if i.ID == id {
			return i, true
		}
	}
	return chart.Interpretation{}, false
}

// ListInterpretations 返回某逻辑图表的全部解释（含已失效旧结论）。
func (s *Store) ListInterpretations(chartID string) []chart.Interpretation {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []chart.Interpretation
	for _, i := range s.interpretations {
		if chartID == "" || i.ChartID == chartID {
			out = append(out, i)
		}
	}
	return out
}

// CurrentInterpretations 只返回仍 valid 的当前结论。
func (s *Store) CurrentInterpretations(chartID string) []chart.Interpretation {
	all := s.ListInterpretations(chartID)
	var out []chart.Interpretation
	for _, i := range all {
		if i.Status == "valid" {
			out = append(out, i)
		}
	}
	return out
}

// InvalidateInterpretations 把某图表全部 valid 结论标记为 stale（截图换版后旧结论失效）。
func (s *Store) InvalidateInterpretations(chartID, reason string, at time.Time) ([]chart.Interpretation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var changed []chart.Interpretation
	for i := range s.interpretations {
		it := &s.interpretations[i]
		if it.ChartID == chartID && it.Status == "valid" {
			it.Status = "stale"
			it.StaleReason = reason
			t := at
			it.InvalidatedAt = &t
			changed = append(changed, *it)
		}
	}
	if len(changed) > 0 {
		if err := s.saveLocked(fileInterpretations, s.interpretations); err != nil {
			return nil, err
		}
	}
	return changed, nil
}

// InvalidateInterpretationsByVersions 只把绑定到指定（已被取代的）版本的 valid 结论标记 stale。
// 这样重复换版或替换为同一版本时，不会误伤新版本上的当前结论。
func (s *Store) InvalidateInterpretationsByVersions(versionIDs []string, reason string, at time.Time) ([]chart.Interpretation, error) {
	if len(versionIDs) == 0 {
		return nil, nil
	}
	wanted := make(map[string]bool, len(versionIDs))
	for _, id := range versionIDs {
		wanted[id] = true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var changed []chart.Interpretation
	for i := range s.interpretations {
		it := &s.interpretations[i]
		if wanted[it.VersionID] && it.Status == "valid" {
			it.Status = "stale"
			it.StaleReason = reason
			t := at
			it.InvalidatedAt = &t
			changed = append(changed, *it)
		}
	}
	if len(changed) > 0 {
		if err := s.saveLocked(fileInterpretations, s.interpretations); err != nil {
			return nil, err
		}
	}
	return changed, nil
}

// PutReport 按 ID 插入或更新分析报告。
func (s *Store) PutReport(r chart.AnalysisReport) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	upsert(&s.reports, r, func(x chart.AnalysisReport) string { return x.ID })
	return s.saveLocked(fileReports, s.reports)
}

// GetReport 按 ID 取报告。
func (s *Store) GetReport(id string) (chart.AnalysisReport, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.reports {
		if r.ID == id {
			return r, true
		}
	}
	return chart.AnalysisReport{}, false
}

// ListReports 返回全部报告。
func (s *Store) ListReports() []chart.AnalysisReport {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]chart.AnalysisReport(nil), s.reports...)
}
