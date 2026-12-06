// Package weakarea 结合变更代码与变异结果定位测试薄弱区域。
//
// 高覆盖率不等于断言充分：即使覆盖率 100%，存活变异仍说明断言缺失。
// 因此评分以变异存活率为主、覆盖率缺口为辅。
package weakarea

import (
	"sort"
	"time"

	"mutriage/domain"
	"mutriage/internal/changes"
	"mutriage/internal/coverage"
	"mutriage/internal/mutation"
)

// Analyze 针对每个发生变更的文件版本计算薄弱度。
func Analyze(changeStore *changes.Store, engine *mutation.Engine,
	covStore *coverage.Store, at time.Time) domain.WeakAreaReport {
	allChanges := changeStore.List()

	// 同一文件版本可能对应多次变更，先聚合。
	type key struct {
		path, version, sha string
	}
	grouped := make(map[key][]domain.Change)
	for _, c := range allChanges {
		k := key{c.File.Path, c.File.Version, c.File.SHA256}
		grouped[k] = append(grouped[k], c)
	}

	areas := make([]domain.WeakArea, 0, len(grouped))
	latest := engine.AllLatest()
	for k, group := range grouped {
		fv := domain.FileVersion{Path: k.path, Version: k.version, SHA256: k.sha}
		area := domain.WeakArea{File: fv}

		changeIDs := make(map[string]bool)
		trackable := make(map[int]bool)
		for _, c := range group {
			changeIDs[c.ID] = true
			for _, line := range changes.Lines(c) {
				trackable[line] = true
			}
		}
		area.ChangeID = firstChangeID(group)

		for _, result := range latest {
			mutant, err := engine.Get(result.MutantID)
			if err != nil || !changeIDs[mutant.ChangeID] {
				continue
			}
			area.MutantTotal++
			switch result.Verdict {
			case domain.MutantKilled:
				area.Killed++
			case domain.MutantSurvived:
				area.Survived++
			case domain.MutantTimeoutOnly:
				area.TimeoutOnly++
			}
		}

		if snap, ok := covStore.Latest(fv); ok {
			area.CoveragePct = snap.CoveragePct
			changeLines := make([]int, 0, len(trackable))
			for line := range trackable {
				changeLines = append(changeLines, line)
			}
			area.UncoveredRanges = coverage.UncoveredRanges(snap, changeLines)
		}

		area.WeaknessScore = domain.WeaknessScore(
			area.MutantTotal, area.Survived, area.TimeoutOnly, area.CoveragePct)
		areas = append(areas, area)
	}

	sort.Slice(areas, func(i, j int) bool {
		if areas[i].WeaknessScore != areas[j].WeaknessScore {
			return areas[i].WeaknessScore > areas[j].WeaknessScore
		}
		if areas[i].File.Path != areas[j].File.Path {
			return areas[i].File.Path < areas[j].File.Path
		}
		return areas[i].File.Version < areas[j].File.Version
	})

	return domain.WeakAreaReport{GeneratedAt: at, Areas: areas}
}

func firstChangeID(group []domain.Change) string {
	if len(group) == 0 {
		return ""
	}
	first := group[0].ID
	for _, c := range group[1:] {
		if c.ID < first {
			first = c.ID
		}
	}
	return first
}
