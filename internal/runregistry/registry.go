// Package runregistry 维护单调递增的运行编号及其测试版本。
package runregistry

import (
	"errors"
	"sort"
	"time"

	"mutriage/domain"
)

// ErrEmptyTestVersion 表示开始一次运行时未提供测试版本。
var ErrEmptyTestVersion = errors.New("runregistry: test version must not be empty")

// Registry 记录运行历史并分配运行编号。
type Registry struct {
	runs []domain.Run
}

// New 创建空注册表。
func New() *Registry {
	return &Registry{}
}

// Start 以给定测试版本开始一次新运行，编号在历史最大值上 +1。
func (r *Registry) Start(testVersion string, at time.Time, note string) (domain.Run, error) {
	if testVersion == "" {
		return domain.Run{}, ErrEmptyTestVersion
	}
	run := domain.Run{
		Number:      r.nextNumber(),
		TestVersion: testVersion,
		StartedAt:   at,
		Note:        note,
	}
	r.runs = append(r.runs, run)
	return run, nil
}

// Get 按编号取回运行；不存在时 ok 为 false。
func (r *Registry) Get(number int) (domain.Run, bool) {
	for _, run := range r.runs {
		if run.Number == number {
			return run, true
		}
	}
	return domain.Run{}, false
}

// Latest 返回最近一次运行；尚无运行时 ok 为 false。
func (r *Registry) Latest() (domain.Run, bool) {
	if len(r.runs) == 0 {
		return domain.Run{}, false
	}
	return r.runs[len(r.runs)-1], true
}

// All 返回全部运行，按编号升序。
func (r *Registry) All() []domain.Run {
	return append([]domain.Run(nil), r.runs...)
}

// Load 用持久化的运行历史重建注册表，调用前注册表必须为空。
func (r *Registry) Load(runs []domain.Run) {
	r.runs = append([]domain.Run(nil), runs...)
	sort.Slice(r.runs, func(i, j int) bool {
		return r.runs[i].Number < r.runs[j].Number
	})
}

func (r *Registry) nextNumber() int {
	max := 0
	for _, run := range r.runs {
		if run.Number > max {
			max = run.Number
		}
	}
	return max + 1
}
