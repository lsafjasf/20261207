package memory

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Store 把事实、回答（含使用记录快照）、核对失败与时间冲突
// 分别落到 dataDir 下的 JSON 文件。过期判断只追加状态，旧值保留。
type Store struct {
	dir string
}

type storeData struct {
	Facts     []*Fact         `json:"facts"`
	Answers   []*Answer       `json:"answers"`
	Failures  []VerifyFailure `json:"failures"`
	Conflicts []Conflict      `json:"conflicts"`
}

func NewStore(dir string) *Store {
	return &Store{dir: dir}
}

func (s *Store) path(name string) string {
	return filepath.Join(s.dir, name)
}

// Load 从 JSON 文件恢复全部状态；文件缺失时视为空集合。
func (s *Store) Load() ([]*Fact, []*Answer, []VerifyFailure, []Conflict, error) {
	var d storeData
	for _, file := range []struct {
		name   string
		target any
	}{
		{"facts.json", &d.Facts},
		{"answers.json", &d.Answers},
		{"failures.json", &d.Failures},
		{"conflicts.json", &d.Conflicts},
	} {
		raw, err := os.ReadFile(s.path(file.name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, nil, nil, nil, fmt.Errorf("read %s: %w", file.name, err)
		}
		if err := json.Unmarshal(raw, file.target); err != nil {
			return nil, nil, nil, nil, fmt.Errorf("parse %s: %w", file.name, err)
		}
	}
	return d.Facts, d.Answers, d.Failures, d.Conflicts, nil
}

// Save 把当前全量状态原子地写入各 JSON 文件。
func (s *Store) Save(facts []*Fact, answers []*Answer, failures []VerifyFailure, conflicts []Conflict) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	files := []struct {
		name string
		data any
	}{
		{"facts.json", facts},
		{"answers.json", answers},
		{"failures.json", failures},
		{"conflicts.json", conflicts},
	}
	for _, f := range files {
		raw, err := json.MarshalIndent(f.data, "", "  ")
		if err != nil {
			return fmt.Errorf("encode %s: %w", f.name, err)
		}
		tmp := s.path(f.name + ".tmp")
		if err := os.WriteFile(tmp, raw, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", f.name, err)
		}
		if err := os.Rename(tmp, s.path(f.name)); err != nil {
			return fmt.Errorf("rename %s: %w", f.name, err)
		}
	}
	return nil
}
