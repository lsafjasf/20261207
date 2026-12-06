// Package changes 登记按文件版本隔离的代码变更。
package changes

import (
	"errors"
	"fmt"
	"sort"

	"mutriage/domain"
)

// ErrNotFound 表示变更不存在。
var ErrNotFound = errors.New("changes: change not found")

// Store 保存变更记录。
type Store struct {
	byID map[string]domain.Change
}

// New 创建空变更存储。
func New() *Store {
	return &Store{byID: make(map[string]domain.Change)}
}

// Load 用持久化变更重建存储，调用前存储必须为空。
func (s *Store) Load(all []domain.Change) error {
	for _, c := range all {
		if err := s.Add(c); err != nil {
			return err
		}
	}
	return nil
}

// Add 登记一次变更。
func (s *Store) Add(c domain.Change) error {
	if _, ok := s.byID[c.ID]; ok {
		return fmt.Errorf("changes: duplicate change id %s", c.ID)
	}
	s.byID[c.ID] = c
	return nil
}

// Get 取回变更。
func (s *Store) Get(id string) (domain.Change, error) {
	c, ok := s.byID[id]
	if !ok {
		return domain.Change{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	return c, nil
}

// List 返回全部变更，按 ID 排序。
func (s *Store) List() []domain.Change {
	out := make([]domain.Change, 0, len(s.byID))
	for _, c := range s.byID {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ByFile 返回某文件版本的变更。
func (s *Store) ByFile(fv domain.FileVersion) []domain.Change {
	out := make([]domain.Change, 0)
	for _, c := range s.byID {
		if c.File.Path == fv.Path && c.File.Version == fv.Version {
			out = append(out, c)
		}
	}
	return out
}

// Lines 返回某次变更涉及的全部行，排序去重。
func Lines(c domain.Change) []int {
	set := make(map[int]bool)
	for _, r := range c.Lines {
		for line := r.Start; line <= r.End; line++ {
			set[line] = true
		}
	}
	out := make([]int, 0, len(set))
	for line := range set {
		out = append(out, line)
	}
	sort.Ints(out)
	return out
}
