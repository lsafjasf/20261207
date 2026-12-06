package store

import (
	"github.com/lsafjasf/20261207/internal/chart"
)

// PutVersion 按 ID 插入或更新截图版本。
func (s *Store) PutVersion(v chart.ChartVersion) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	upsert(&s.versions, v, func(x chart.ChartVersion) string { return x.ID })
	return s.saveLocked(fileVersions, s.versions)
}

// GetVersion 按 ID 取版本。
func (s *Store) GetVersion(id string) (chart.ChartVersion, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, v := range s.versions {
		if v.ID == id {
			return v, true
		}
	}
	return chart.ChartVersion{}, false
}

// ListVersions 返回全部版本（按写入顺序）。
func (s *Store) ListVersions() []chart.ChartVersion {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]chart.ChartVersion(nil), s.versions...)
}

// ActiveVersion 返回某逻辑图表当前 active 的截图版本。
func (s *Store) ActiveVersion(chartID string) (chart.ChartVersion, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.versions) - 1; i >= 0; i-- {
		v := s.versions[i]
		if v.ChartID == chartID && v.Status == "active" {
			return v, true
		}
	}
	return chart.ChartVersion{}, false
}

// SupersedeChartVersions 把某图表除 keepID 外的 active 版本标记为 superseded。
func (s *Store) SupersedeChartVersions(chartID, keepID string) ([]chart.ChartVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var changed []chart.ChartVersion
	for i := range s.versions {
		v := &s.versions[i]
		if v.ChartID == chartID && v.ID != keepID && v.Status == "active" {
			v.Status = "superseded"
			changed = append(changed, *v)
		}
	}
	if err := s.saveLocked(fileVersions, s.versions); err != nil {
		return nil, err
	}
	return changed, nil
}

// SaveRegions 用给定区域整体替换某版本的区域集合（按版本保存原图区域）。
func (s *Store) SaveRegions(versionID string, regions []chart.Region) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := make([]chart.Region, 0, len(s.regions))
	for _, r := range s.regions {
		if r.VersionID != versionID {
			kept = append(kept, r)
		}
	}
	for i := range regions {
		regions[i].VersionID = versionID
		kept = append(kept, regions[i])
	}
	s.regions = kept
	return s.saveLocked(fileRegions, s.regions)
}

// ListRegions 返回某版本的全部原图区域。
func (s *Store) ListRegions(versionID string) []chart.Region {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []chart.Region
	for _, r := range s.regions {
		if r.VersionID == versionID {
			out = append(out, r)
		}
	}
	return out
}

// AllRegions 返回全部区域。
func (s *Store) AllRegions() []chart.Region {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]chart.Region(nil), s.regions...)
}

// MarkCalibrationsStale 把某版本下仍 active 的校准标记为 stale（换版后失效）。
func (s *Store) MarkCalibrationsStale(versionID string) ([]chart.Calibration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var changed []chart.Calibration
	for i := range s.calibrations {
		c := &s.calibrations[i]
		if c.VersionID == versionID && c.Status == "active" {
			c.Status = "stale"
			changed = append(changed, *c)
		}
	}
	if len(changed) > 0 {
		if err := s.saveLocked(fileCalibrations, s.calibrations); err != nil {
			return nil, err
		}
	}
	return changed, nil
}
