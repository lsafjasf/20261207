package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"notescribe/internal/model"
)

var ErrNotFound = errors.New("record not found")

const (
	filePages    = "pages.json"
	fileWords    = "words.json"
	fileFailures = "failures.json"
	fileManual   = "manual_words.json"
	fileAudit    = "audit.json"
)

// Store 把全部领域数据持久化为 data 目录下的 JSON 文件。
type Store struct {
	dir string
	mu  sync.RWMutex
}

func New(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "images"), 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	s := &Store{dir: dir}
	for _, name := range []string{filePages, fileWords, fileFailures, fileManual, fileAudit} {
		if err := s.ensureFile(name); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) ensureFile(name string) error {
	path := filepath.Join(s.dir, name)
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.WriteFile(path, []byte("[]\n"), 0o600)
}

func (s *Store) path(name string) string { return filepath.Join(s.dir, name) }

func readCollection[T any](s *Store, name string) ([]T, error) {
	raw, err := os.ReadFile(s.path(name))
	if err != nil {
		return nil, err
	}
	var items []T
	if len(raw) == 0 {
		return items, nil
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("decode %s: %w", name, err)
	}
	return items, nil
}

func writeCollection[T any](s *Store, name string, items []T) error {
	if items == nil {
		items = []T{}
	}
	raw, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	final := s.path(name)
	tmp := final + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, final)
}

// RLock 为跨集合的只读查询加锁。
func (s *Store) RLock()   { s.mu.RLock() }
func (s *Store) RUnlock() { s.mu.RUnlock() }
func (s *Store) Lock()    { s.mu.Lock() }
func (s *Store) Unlock()  { s.mu.Unlock() }

func (s *Store) LoadPages() ([]model.Page, error) {
	return readCollection[model.Page](s, filePages)
}

func (s *Store) SavePages(pages []model.Page) error {
	return writeCollection(s, filePages, pages)
}

func (s *Store) LoadWords() ([]model.Word, error) {
	return readCollection[model.Word](s, fileWords)
}

func (s *Store) SaveWords(words []model.Word) error {
	return writeCollection(s, fileWords, words)
}

func (s *Store) LoadFailures() ([]model.Failure, error) {
	return readCollection[model.Failure](s, fileFailures)
}

func (s *Store) SaveFailures(failures []model.Failure) error {
	return writeCollection(s, fileFailures, failures)
}

func (s *Store) LoadManualWords() ([]model.ManualWord, error) {
	return readCollection[model.ManualWord](s, fileManual)
}

func (s *Store) SaveManualWords(items []model.ManualWord) error {
	return writeCollection(s, fileManual, items)
}

func (s *Store) LoadAudit() ([]model.AuditEvent, error) {
	return readCollection[model.AuditEvent](s, fileAudit)
}

func (s *Store) SaveAudit(events []model.AuditEvent) error {
	return writeCollection(s, fileAudit, events)
}

// Dir 暴露数据目录，mock 图像等二进制资源写在这里。
func (s *Store) Dir() string { return s.dir }
