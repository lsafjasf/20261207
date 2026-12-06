// Package revision 以 append-only 方式保存锚点改派记录。
//
// 每条记录都保留改派前的旧值，并持久化到 JSON 文件。
package revision

import (
	"sync"

	"speakerdesk/domain"
	"speakerdesk/internal/jsonstore"
)

// Store 是带文件持久化的修订日志。
type Store struct {
	mu    sync.Mutex
	path  string
	items []domain.Revision
}

// Open 打开 path；文件不存在则创建空日志。
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	found, err := jsonstore.Load(path, &s.items)
	if err != nil {
		return nil, err
	}
	if !found {
		s.items = []domain.Revision{}
	}
	return s, nil
}

// Append 追加一条修订并原子落盘。
func (s *Store) Append(rev domain.Revision) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items = append(s.items, rev)
	return jsonstore.WriteAtomic(s.path, s.items)
}

// List 返回修订记录的副本。
func (s *Store) List() []domain.Revision {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.Revision, len(s.items))
	copy(out, s.items)
	return out
}
