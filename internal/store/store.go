package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// ErrNotFound 表示目标记录不存在。
var ErrNotFound = errors.New("record not found")

// Store 把每一类数据持久化到 data 目录下独立的 JSON 文件。
type Store struct {
	dir string
	mu  sync.RWMutex
}

func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	return &Store{dir: dir}, nil
}

func tablePath[T any](dir, name string) string {
	return filepath.Join(dir, name+".json")
}

// load 读取整张表；文件不存在时返回空切片。
func load[T any](s *Store, name string) ([]T, error) {
	path := tablePath[T](s.dir, name)
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return []T{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	if len(raw) == 0 {
		return []T{}, nil
	}
	var rows []T
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("decode %s: %w", name, err)
	}
	return rows, nil
}

// save 原子写入整张表（临时文件 + rename）。
func save[T any](s *Store, name string, rows []T) error {
	if rows == nil {
		rows = []T{}
	}
	raw, err := json.MarshalIndent(rows, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", name, err)
	}
	path := tablePath[T](s.dir, name)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("commit %s: %w", name, err)
	}
	return nil
}

// Lock / Unlock 供 Service 在一次事务内组合多张表。
func (s *Store) Lock()    { s.mu.Lock() }
func (s *Store) Unlock()  { s.mu.Unlock() }
func (s *Store) RLock()   { s.mu.RLock() }
func (s *Store) RUnlock() { s.mu.RUnlock() }

// File 名称常量，保证各表文件名集中管理。
const (
	TableDecks       = "decks"
	TableAnnotations = "annotations"
	TableEvidence    = "evidence"
	TableSnapshots   = "snapshots"
	TableRollbacks   = "rollback_points"
	TableLeases      = "leases"
)
