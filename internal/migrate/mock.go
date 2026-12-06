package migrate

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// LoadManifest 从本地 JSON 文件读取迁移场景清单。
func LoadManifest(path string) (*Manifest, error) {
	var m Manifest
	if err := readJSONFile(path, &m); err != nil {
		return nil, fmt.Errorf("读取场景清单 %s 失败: %w", path, err)
	}
	if len(m.Repositories) == 0 {
		return nil, fmt.Errorf("场景清单 %s 中没有仓库", path)
	}
	dir := filepath.Dir(path)
	if m.MockBuilds == "" {
		m.MockBuilds = "builds.json"
	}
	if m.Confirmations == "" {
		m.Confirmations = "confirmations.json"
	}
	// 相对路径基于清单所在目录解析。
	if !filepath.IsAbs(m.MockBuilds) {
		m.MockBuilds = filepath.Join(dir, m.MockBuilds)
	}
	if !filepath.IsAbs(m.Confirmations) {
		m.Confirmations = filepath.Join(dir, m.Confirmations)
	}
	return &m, nil
}

// LoadBuildFile 读取本地 mock 构建结果。
func LoadBuildFile(path string) (*BuildFile, error) {
	var f BuildFile
	if err := readJSONFile(path, &f); err != nil {
		return nil, fmt.Errorf("读取 mock 构建结果 %s 失败: %w", path, err)
	}
	return &f, nil
}

// LoadConfirmationFile 读取受影响仓库确认记录。
func LoadConfirmationFile(path string) (*ConfirmationFile, error) {
	var f ConfirmationFile
	if err := readJSONFile(path, &f); err != nil {
		return nil, fmt.Errorf("读取确认记录 %s 失败: %w", path, err)
	}
	return &f, nil
}

func readJSONFile(path string, dst any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		return fmt.Errorf("文件为空: %s", path)
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("JSON 解析失败: %w", err)
	}
	return nil
}

// BuildIndex 按 repo@version 索引 mock 构建结果。
type BuildIndex struct {
	byKey map[string]*BuildResult
}

func NewBuildIndex(f *BuildFile) *BuildIndex {
	idx := &BuildIndex{byKey: map[string]*BuildResult{}}
	if f == nil {
		return idx
	}
	for i := range f.Builds {
		b := &f.Builds[i]
		if b.Source == "" {
			b.Source = "local-mock"
		}
		idx.byKey[BuildKey(b.Repo, b.Version)] = b
	}
	return idx
}

// Lookup 返回 repo@version 的 mock 构建结果；不存在返回 nil。
func (i *BuildIndex) Lookup(repo, version string) *BuildResult {
	if i == nil {
		return nil
	}
	return i.byKey[BuildKey(repo, version)]
}

// BuildKey 生成构建索引键。
func BuildKey(repo, version string) string {
	return repo + "@" + version
}

// ConfirmationIndex 按 受影响仓库|上游仓库|上游版本 索引确认记录。
type ConfirmationIndex struct {
	byKey map[string]*Confirmation
}

func NewConfirmationIndex(f *ConfirmationFile) *ConfirmationIndex {
	idx := &ConfirmationIndex{byKey: map[string]*Confirmation{}}
	if f != nil {
		for i := range f.Confirmations {
			c := &f.Confirmations[i]
			idx.byKey[ConfirmationKey(c.Repo, c.ForUpstream, c.ForVersion)] = c
		}
	}
	return idx
}

// ConfirmationKey 生成确认索引键。
func ConfirmationKey(affectedRepo, upstream, version string) string {
	return affectedRepo + "|" + upstream + "@" + version
}

// Lookup 返回某受影响仓库对 upstream@version 的确认；无记录返回 nil。
func (i *ConfirmationIndex) Lookup(affectedRepo, upstream, version string) *Confirmation {
	if i == nil {
		return nil
	}
	return i.byKey[ConfirmationKey(affectedRepo, upstream, version)]
}

// Upsert 写入或更新一条确认（运行时确认闸门使用）。
func (i *ConfirmationIndex) Upsert(c Confirmation) *Confirmation {
	cp := c
	i.byKey[ConfirmationKey(c.Repo, c.ForUpstream, c.ForVersion)] = &cp
	return &cp
}

// All 返回全部确认记录（按 key 排序由调用方处理）。
func (i *ConfirmationIndex) All() []Confirmation {
	out := make([]Confirmation, 0, len(i.byKey))
	for _, c := range i.byKey {
		out = append(out, *c)
	}
	return out
}
