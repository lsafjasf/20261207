// Package uncovered 按文件版本单独列出未覆盖路径。
//
// 每个条目保留发现时的历史快照 ID、运行编号与处理状态；
// 同一文件新版本产生的条目独立存放，不覆盖旧版本历史。
package uncovered

import (
	"sort"
	"time"

	"mutriage/domain"
)

// Store 保存未覆盖路径条目。
type Store struct {
	items []domain.UncoveredPath
	seq   int
}

// New 创建空存储。
func New() *Store {
	return &Store{}
}

// LastSeq 返回当前已用的最大自增序号，用于持久化后恢复。
func (s *Store) LastSeq() int {
	return s.seq
}

// Load 用持久化条目重建存储并恢复自增序号，调用前存储必须为空。
func (s *Store) Load(items []domain.UncoveredPath, seq int) {
	s.items = append([]domain.UncoveredPath(nil), items...)
	s.seq = seq
}

// AddFromSnapshot 依据快照与未覆盖区间生成条目。
// 已存在相同（文件版本 + 行区间 + 运行编号）的条目时跳过，保证幂等。
func (s *Store) AddFromSnapshot(snap domain.CoverageSnapshot,
	ranges []domain.LineRange, at time.Time) []domain.UncoveredPath {
	added := make([]domain.UncoveredPath, 0, len(ranges))
	for _, lines := range ranges {
		if s.exists(snap.File, snap.RunNumber, lines) {
			continue
		}
		s.seq++
		item := domain.UncoveredPath{
			ID:         uncoveredID(s.seq),
			File:       snap.File,
			Lines:      lines,
			RunNumber:  snap.RunNumber,
			Discovered: at,
			State:      domain.TriageOpen,
			SnapshotID: snapshotID(snap),
		}
		s.items = append(s.items, item)
		added = append(added, item)
	}
	return added
}

// SetState 更新条目处理状态并记录理由。
func (s *Store) SetState(id string, state domain.TriageState, reason string) bool {
	for i := range s.items {
		if s.items[i].ID == id {
			s.items[i].State = state
			s.items[i].Reason = reason
			return true
		}
	}
	return false
}

// ListByVersion 返回某文件版本的未覆盖路径，按起始行排序。
func (s *Store) ListByVersion(fv domain.FileVersion) []domain.UncoveredPath {
	out := make([]domain.UncoveredPath, 0)
	for _, item := range s.items {
		if sameVersion(item.File, fv) {
			out = append(out, item)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Lines.Start < out[j].Lines.Start })
	return out
}

// All 返回全部未覆盖路径，先按文件版本再按行排序。
func (s *Store) All() []domain.UncoveredPath {
	out := append([]domain.UncoveredPath(nil), s.items...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].File.Path != out[j].File.Path {
			return out[i].File.Path < out[j].File.Path
		}
		if out[i].File.Version != out[j].File.Version {
			return out[i].File.Version < out[j].File.Version
		}
		return out[i].Lines.Start < out[j].Lines.Start
	})
	return out
}

func (s *Store) exists(fv domain.FileVersion, run int, lines domain.LineRange) bool {
	for _, item := range s.items {
		if item.RunNumber == run && item.Lines == lines && sameVersion(item.File, fv) {
			return true
		}
	}
	return false
}

func sameVersion(a, b domain.FileVersion) bool {
	return a.Path == b.Path && a.Version == b.Version && a.SHA256 == b.SHA256
}

func uncoveredID(seq int) string {
	return "up-" + pad(seq)
}

func snapshotID(snap domain.CoverageSnapshot) string {
	return "cov-" + snap.File.Path + "@" + snap.File.Version + "#run-" + itoa(snap.RunNumber)
}

func pad(seq int) string {
	const width = 4
	digits := itoa(seq)
	for len(digits) < width {
		digits = "0" + digits
	}
	return digits
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
