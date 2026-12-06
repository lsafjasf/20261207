// Package coverage 按文件版本保存覆盖率历史快照，并派生未覆盖路径。
//
// 历史覆盖率不能替代当前验证：每个文件版本的快照独立保留，
// 新版本不会覆盖旧版本，未覆盖路径也按文件版本单独列出。
package coverage

import (
	"sort"
	"time"

	"mutriage/domain"
)

// Store 保存各文件版本的覆盖率快照。
type Store struct {
	snapshots []domain.CoverageSnapshot
}

// New 创建空快照存储。
func New() *Store {
	return &Store{}
}

// Load 用持久化快照重建存储，调用前存储必须为空。
func (s *Store) Load(snapshots []domain.CoverageSnapshot) {
	s.snapshots = append([]domain.CoverageSnapshot(nil), snapshots...)
}

// Add 登记一份覆盖率快照，覆盖行行会被排序去重并重算覆盖率。
// changeLines 为该文件版本的可追踪行（变更行），覆盖率以它为分母。
func (s *Store) Add(fv domain.FileVersion, run domain.Run, covered []int,
	changeLines []int, at time.Time) domain.CoverageSnapshot {
	coveredSet := toSet(covered)
	trackable := toSet(changeLines)

	coveredLines := make([]int, 0, len(coveredSet))
	for line := range coveredSet {
		if len(trackable) == 0 || trackable[line] {
			coveredLines = append(coveredLines, line)
		}
	}
	sort.Ints(coveredLines)

	pct := 0.0
	if len(trackable) > 0 {
		hit := 0
		for line := range trackable {
			if coveredSet[line] {
				hit++
			}
		}
		pct = float64(hit) / float64(len(trackable))
	}

	snap := domain.CoverageSnapshot{
		File:         fv,
		RunNumber:    run.Number,
		TestVersion:  run.TestVersion,
		CoveredLines: coveredLines,
		RecordedAt:   at,
		CoveragePct:  pct,
	}
	s.snapshots = append(s.snapshots, snap)
	return snap
}

// Snapshots 返回某文件版本的全部历史快照，按运行编号升序。
func (s *Store) Snapshots(fv domain.FileVersion) []domain.CoverageSnapshot {
	out := make([]domain.CoverageSnapshot, 0)
	for _, snap := range s.snapshots {
		if sameVersion(snap.File, fv) {
			out = append(out, snap)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RunNumber < out[j].RunNumber })
	return out
}

// AllSnapshots 返回全部历史快照。
func (s *Store) AllSnapshots() []domain.CoverageSnapshot {
	out := append([]domain.CoverageSnapshot(nil), s.snapshots...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].RunNumber != out[j].RunNumber {
			return out[i].RunNumber < out[j].RunNumber
		}
		return out[i].File.Path < out[j].File.Path
	})
	return out
}

// Latest 返回某文件版本最新一次快照；不存在时 ok 为 false。
func (s *Store) Latest(fv domain.FileVersion) (domain.CoverageSnapshot, bool) {
	history := s.Snapshots(fv)
	if len(history) == 0 {
		return domain.CoverageSnapshot{}, false
	}
	return history[len(history)-1], true
}

// UncoveredRanges 根据快照与变更行计算未覆盖的连续行区间。
func UncoveredRanges(snap domain.CoverageSnapshot, changeLines []int) []domain.LineRange {
	covered := toSet(snap.CoveredLines)
	missed := make([]int, 0)
	for _, line := range changeLines {
		if !covered[line] {
			missed = append(missed, line)
		}
	}
	sort.Ints(missed)
	return toRanges(missed)
}

func sameVersion(a, b domain.FileVersion) bool {
	return a.Path == b.Path && a.Version == b.Version && a.SHA256 == b.SHA256
}

func toSet(lines []int) map[int]bool {
	set := make(map[int]bool, len(lines))
	for _, l := range lines {
		set[l] = true
	}
	return set
}

func toRanges(sorted []int) []domain.LineRange {
	ranges := make([]domain.LineRange, 0)
	for _, line := range sorted {
		if n := len(ranges); n > 0 && ranges[n-1].End+1 == line {
			ranges[n-1].End = line
			continue
		}
		ranges = append(ranges, domain.LineRange{Start: line, End: line})
	}
	return ranges
}
