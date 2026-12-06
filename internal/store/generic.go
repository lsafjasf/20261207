package store

// Load 读取整张表。
func Load[T any](s *Store, name string) ([]T, error) {
	s.RLock()
	defer s.RUnlock()
	return load[T](s, name)
}

// Save 原子写入整张表。
func Save[T any](s *Store, name string, rows []T) error {
	s.Lock()
	defer s.Unlock()
	return save(s, name, rows)
}
