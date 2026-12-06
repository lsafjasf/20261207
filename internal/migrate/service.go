package migrate

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Config 是编排服务的路径与时钟配置。
type Config struct {
	ManifestPath       string // mock/scenario.json
	ArchiveDir         string // 归档目录（receipt / batches / rollbacks）
	StatePath          string // 生效版本状态 JSON
	ConfirmOverlayPath string // 运行时确认覆盖层 JSON
	Clock              func() time.Time
}

// Service 是迁移编排服务：计算依赖、执行批次迁移、归档证据与回滚点、处理回退。
type Service struct {
	cfg       Config
	manifest  *Manifest
	graph     *Graph
	builds    *BuildIndex
	confs     *ConfirmationIndex
	baseConfs *ConfirmationFile
	overlay   *ConfirmationFile
	arch      *Archiver
	state     *State
	mu        sync.Mutex
	clock     func() time.Time
}

// NewService 装载清单、本地 mock 构建结果、确认记录（含运行时覆盖层）与持久化状态。
func NewService(cfg Config) (*Service, error) {
	if cfg.ManifestPath == "" {
		cfg.ManifestPath = filepath.Join("mock", "scenario.json")
	}
	if cfg.ArchiveDir == "" {
		cfg.ArchiveDir = "archive"
	}
	if cfg.StatePath == "" {
		cfg.StatePath = filepath.Join("data", "state.json")
	}
	if cfg.ConfirmOverlayPath == "" {
		cfg.ConfirmOverlayPath = filepath.Join("data", "confirmations.json")
	}
	clock := cfg.Clock
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}

	manifest, err := LoadManifest(cfg.ManifestPath)
	if err != nil {
		return nil, err
	}
	graph, err := BuildGraph(manifest.Repositories)
	if err != nil {
		return nil, err
	}
	buildFile, err := LoadBuildFile(manifest.MockBuilds)
	if err != nil {
		return nil, err
	}
	baseConfs, err := LoadConfirmationFile(manifest.Confirmations)
	if err != nil {
		return nil, err
	}
	confs := NewConfirmationIndex(baseConfs)

	overlay := &ConfirmationFile{Source: "runtime-overlay", Confirmations: []Confirmation{}}
	if raw, err := os.ReadFile(cfg.ConfirmOverlayPath); err == nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, overlay); err != nil {
			return nil, fmt.Errorf("解析确认覆盖层 %s 失败: %w", cfg.ConfirmOverlayPath, err)
		}
		for i := range overlay.Confirmations {
			confs.Upsert(overlay.Confirmations[i])
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	arch, err := NewArchiver(cfg.ArchiveDir)
	if err != nil {
		return nil, err
	}

	state := &State{RunID: manifest.RunID, Versions: map[string]string{}}
	if raw, err := os.ReadFile(cfg.StatePath); err == nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, state); err != nil {
			return nil, fmt.Errorf("解析状态文件 %s 失败: %w", cfg.StatePath, err)
		}
		if state.Versions == nil {
			state.Versions = map[string]string{}
		}
	}
	// 状态中缺失的仓库以清单当前版本播种。
	for _, r := range manifest.Repositories {
		if _, ok := state.Versions[r.ID]; !ok {
			state.Versions[r.ID] = r.CurrentVersion
		}
	}

	return &Service{
		cfg: cfg, manifest: manifest, graph: graph, builds: NewBuildIndex(buildFile),
		confs: confs, baseConfs: baseConfs, overlay: overlay, arch: arch,
		state: state, clock: clock,
	}, nil
}

// Manifest 返回场景清单。
func (s *Service) Manifest() *Manifest { return s.manifest }

// Archiver 返回归档器。
func (s *Service) Archiver() *Archiver { return s.arch }

// BuildIndex 返回 mock 构建索引。
func (s *Service) BuildIndex() *BuildIndex { return s.builds }

// SnapshotState 返回当前生效版本的副本。
func (s *Service) SnapshotState() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotStateLocked()
}

// snapshotStateLocked 返回当前生效版本的副本（调用方持锁）。
func (s *Service) snapshotStateLocked() map[string]string {
	out := make(map[string]string, len(s.state.Versions))
	for k, v := range s.state.Versions {
		out[k] = v
	}
	return out
}

// ComputePlan 计算当前配置下的迁移计划（不写归档）。
func (s *Service) ComputePlan() *Plan {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := &Planner{Manifest: s.manifest, Graph: s.graph, Builds: s.builds, Confirmations: s.confs, Clock: s.clock}
	return p.Compute()
}

// Confirm 记录一条受影响仓库确认，并持久化到运行时覆盖层。
func (s *Service) Confirm(affectedRepo, upstream, version string, confirmed bool, by, note string) (*Confirmation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.graph.Repos[affectedRepo]; !ok {
		return nil, fmt.Errorf("受影响仓库不存在: %s", affectedRepo)
	}
	if _, ok := s.graph.Repos[upstream]; !ok {
		return nil, fmt.Errorf("上游仓库不存在: %s", upstream)
	}
	now := s.clock()
	c := Confirmation{
		Repo: affectedRepo, ForUpstream: upstream, ForVersion: version,
		Confirmed: confirmed, ConfirmedBy: by, ConfirmedAt: &now, Note: note,
	}
	s.confs.Upsert(c)
	// 覆盖层按 key 去重后追加/更新。
	key := ConfirmationKey(affectedRepo, upstream, version)
	replaced := false
	for i := range s.overlay.Confirmations {
		oc := s.overlay.Confirmations[i]
		if ConfirmationKey(oc.Repo, oc.ForUpstream, oc.ForVersion) == key {
			s.overlay.Confirmations[i] = c
			replaced = true
			break
		}
	}
	if !replaced {
		s.overlay.Confirmations = append(s.overlay.Confirmations, c)
	}
	if err := WriteJSONAtomic(s.cfg.ConfirmOverlayPath, s.overlay); err != nil {
		return nil, err
	}
	return &c, nil
}

// ResetRuntime 把生效版本重置为清单当前版本并丢弃运行时确认覆盖层；
// 供可重复执行的演示脚本使用。
func (s *Service) ResetRuntime() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = &State{RunID: s.manifest.RunID, Versions: map[string]string{}}
	for _, r := range s.manifest.Repositories {
		s.state.Versions[r.ID] = r.CurrentVersion
	}
	s.state.UpdatedAt = s.clock()
	if err := WriteJSONAtomic(s.cfg.StatePath, s.state); err != nil {
		return err
	}
	s.overlay = &ConfirmationFile{Source: "runtime-overlay", Confirmations: []Confirmation{}}
	_ = os.Remove(s.cfg.ConfirmOverlayPath)
	s.confs = NewConfirmationIndex(s.baseConfs)
	return nil
}

// saveStateLocked 原子持久化当前状态（调用方持锁）。
func (s *Service) saveStateLocked() error {
	s.state.UpdatedAt = s.clock()
	return WriteJSONAtomic(s.cfg.StatePath, s.state)
}
