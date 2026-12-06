// Package service 是变异测试分诊系统的门面，串联各子系统并负责 JSON 持久化。
//
// 持久化分两个文件：
//   - state.json：运行、变更、变异、覆盖率、未覆盖路径、分诊记录的整体状态；
//   - triage-archive.json：仅存放校验通过并归档的忽略记录，append 保留历史。
package service

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"mutriage/domain"
	"mutriage/internal/changes"
	"mutriage/internal/coverage"
	"mutriage/internal/jsonstore"
	"mutriage/internal/mockassert"
	"mutriage/internal/mutation"
	"mutriage/internal/runregistry"
	"mutriage/internal/triage"
	"mutriage/internal/uncovered"
)

// 默认数据文件名。
const (
	stateFile   = "state.json"
	archiveFile = "triage-archive.json"
)

// ErrNotFound 统一对外的未找到错误前缀。
var ErrNotFound = errors.New("service: not found")

// State 是可序列化的整体状态快照。
type State struct {
	Snapshots    []domain.CoverageSnapshot          `json:"snapshots"`
	Uncovered    []domain.UncoveredPath             `json:"uncovered"`
	Changes      []domain.Change                    `json:"changes"`
	Mutants      []domain.Mutant                    `json:"mutants"`
	Runs         []domain.Run                       `json:"runs"`
	Results      map[string][]domain.MutationResult `json:"results"`
	Triage       []domain.TriageRecord              `json:"triage"`
	UncoveredSeq int                                `json:"uncoveredSeq"`
	SavedAt      time.Time                          `json:"savedAt"`
}

// ArchiveFile 是 triage-archive.json 的结构。
type ArchiveFile struct {
	Records   []domain.TriageRecord `json:"records"`
	UpdatedAt time.Time             `json:"updatedAt"`
}

// Service 组合所有子系统，方法内部加锁，可被 HTTP handler 并发调用。
type Service struct {
	mu        sync.Mutex
	dir       string
	clock     func() time.Time
	mock      *mockassert.Source
	changes   *changes.Store
	mutation  *mutation.Engine
	runs      *runregistry.Registry
	coverage  *coverage.Store
	uncovered *uncovered.Store
	triage    *triage.Store
}

// New 构建空服务，数据目录延迟到首次保存时创建。
func New(dir string, mock *mockassert.Source) *Service {
	return &Service{
		dir:       dir,
		clock:     time.Now,
		mock:      mock,
		changes:   changes.New(),
		mutation:  mutation.New(),
		runs:      runregistry.New(),
		coverage:  coverage.New(),
		uncovered: uncovered.New(),
		triage:    triage.New(),
	}
}

// WithClock 注入固定时钟，便于确定性测试与演示。
func (s *Service) WithClock(clock func() time.Time) *Service {
	s.clock = clock
	return s
}

func (s *Service) now() time.Time { return s.clock().UTC() }

func (s *Service) statePath() string   { return filepath.Join(s.dir, stateFile) }
func (s *Service) archivePath() string { return filepath.Join(s.dir, archiveFile) }

// Save 把整体状态原子写入 state.json。
func (s *Service) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked()
}

func (s *Service) saveLocked() error {
	state := State{
		Snapshots:    s.coverage.AllSnapshots(),
		Uncovered:    s.uncovered.All(),
		Changes:      s.changes.List(),
		Mutants:      s.mutation.List(),
		Runs:         s.runs.All(),
		Results:      collectResults(s.mutation, s.mutation.List()),
		Triage:       s.triage.List(),
		UncoveredSeq: s.uncovered.LastSeq(),
		SavedAt:      s.now(),
	}
	return jsonstore.WriteAtomic(s.statePath(), state)
}

// Load 从 state.json 恢复状态；文件不存在时返回 false 且不报错。
func (s *Service) Load() (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var state State
	found, err := jsonstore.Load(s.statePath(), &state)
	if err != nil || !found {
		return found, err
	}
	if err := s.hydrate(&state); err != nil {
		return false, err
	}
	return true, nil
}

// ensureDir 确保数据目录存在。
func ensureDir(dir string) error {
	return os.MkdirAll(dir, 0o755)
}
