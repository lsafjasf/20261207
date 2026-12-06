package service

import (
	"errors"
	"fmt"

	"mutriage/domain"
	"mutriage/internal/changes"
	"mutriage/internal/coverage"
	"mutriage/internal/weakarea"
)

// RegisterChange 登记一次按文件版本隔离的代码变更。
func (s *Service) RegisterChange(c domain.Change) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := validateFileVersion(c.File); err != nil {
		return err
	}
	if len(c.Lines) == 0 {
		return errors.New("service: change must contain at least one line range")
	}
	return s.changes.Add(c)
}

// ListChanges 返回全部变更。
func (s *Service) ListChanges() []domain.Change {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changes.List()
}

// AddMutant 登记变异体，并校验它引用的变更存在且文件版本一致。
func (s *Service) AddMutant(m domain.Mutant) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := validateFileVersion(m.File); err != nil {
		return err
	}
	change, err := s.changes.Get(m.ChangeID)
	if err != nil {
		return err
	}
	if change.File != m.File {
		return fmt.Errorf("service: mutant file version does not match change %s", m.ChangeID)
	}
	return s.mutation.Add(m)
}

// ListMutants 返回全部变异体。
func (s *Service) ListMutants() []domain.Mutant {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mutation.List()
}

// StartRun 以测试版本开始一次新运行并分配编号。
func (s *Service) StartRun(testVersion, note string) (domain.Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runs.Start(testVersion, s.now(), note)
}

// LatestRun 返回最近一次运行。
func (s *Service) LatestRun() (domain.Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	run, ok := s.runs.Latest()
	if !ok {
		return domain.Run{}, fmt.Errorf("%w: no runs yet", ErrNotFound)
	}
	return run, nil
}

// RunMutant 在指定运行下通过本地 mock 执行一个变异体。
// mock 缺失数据时直接报错，不伪造结果。
func (s *Service) RunMutant(mutantID string, runNumber int) (domain.MutationResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	run, ok := s.runs.Get(runNumber)
	if !ok {
		return domain.MutationResult{}, fmt.Errorf("%w: run %d", ErrNotFound, runNumber)
	}
	result, err := s.mutation.Run(mutantID, run, s.mock)
	if err != nil {
		return domain.MutationResult{}, err
	}
	return result, nil
}

// RunAll 在指定运行下执行 mock 中具备场景数据的全部变异体。
// 返回每个变异体的判定结果；没有场景的变异体跳过并计入 skipped。
func (s *Service) RunAll(runNumber int) (executed []domain.MutationResult, skipped []string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	run, ok := s.runs.Get(runNumber)
	if !ok {
		return nil, nil, fmt.Errorf("%w: run %d", ErrNotFound, runNumber)
	}
	for _, m := range s.mutation.List() {
		if !s.mock.HasScenario(m.ID, run.TestVersion) {
			skipped = append(skipped, m.ID)
			continue
		}
		result, runErr := s.mutation.Run(m.ID, run, s.mock)
		if runErr != nil {
			return nil, nil, runErr
		}
		executed = append(executed, result)
	}
	return executed, skipped, nil
}

// MutationHistory 返回变异体的历次执行结果。
func (s *Service) MutationHistory(mutantID string) ([]domain.MutationResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mutation.History(mutantID)
}

// RecordCoverage 登记某次运行下某文件版本的覆盖率，并派生未覆盖路径。
func (s *Service) RecordCoverage(fv domain.FileVersion, runNumber int,
	coveredLines []int) (domain.CoverageSnapshot, []domain.UncoveredPath, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := validateFileVersion(fv); err != nil {
		return domain.CoverageSnapshot{}, nil, err
	}
	run, ok := s.runs.Get(runNumber)
	if !ok {
		return domain.CoverageSnapshot{}, nil, fmt.Errorf("%w: run %d", ErrNotFound, runNumber)
	}
	changeLines := s.changeLinesLocked(fv)
	snap := s.coverage.Add(fv, run, coveredLines, changeLines, s.now())
	ranges := coverage.UncoveredRanges(snap, changeLines)
	items := s.uncovered.AddFromSnapshot(snap, ranges, s.now())
	return snap, items, nil
}

// CoverageHistory 返回某文件版本的全部历史覆盖率快照。
func (s *Service) CoverageHistory(fv domain.FileVersion) []domain.CoverageSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.coverage.Snapshots(fv)
}

// UncoveredByVersion 按文件版本列出未覆盖路径（含历史快照与处理状态）。
func (s *Service) UncoveredByVersion(fv domain.FileVersion) []domain.UncoveredPath {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.uncovered.ListByVersion(fv)
}

// AllUncovered 返回全部未覆盖路径。
func (s *Service) AllUncovered() []domain.UncoveredPath {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.uncovered.All()
}

// SetUncoveredState 更新未覆盖路径的处理状态。
func (s *Service) SetUncoveredState(id string, state domain.TriageState, reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.uncovered.SetState(id, state, reason) {
		return fmt.Errorf("%w: uncovered path %s", ErrNotFound, id)
	}
	return nil
}

// WeakAreas 结合变更与变异结果生成薄弱区域报告。
func (s *Service) WeakAreas() domain.WeakAreaReport {
	s.mu.Lock()
	defer s.mu.Unlock()
	return weakarea.Analyze(s.changes, s.mutation, s.coverage, s.now())
}

func (s *Service) changeLinesLocked(fv domain.FileVersion) []int {
	set := make(map[int]bool)
	for _, c := range s.changes.ByFile(fv) {
		for _, line := range changes.Lines(c) {
			set[line] = true
		}
	}
	out := make([]int, 0, len(set))
	for line := range set {
		out = append(out, line)
	}
	return out
}

func validateFileVersion(fv domain.FileVersion) error {
	if fv.Path == "" {
		return errors.New("service: file path must not be empty")
	}
	if fv.Version == "" {
		return errors.New("service: file version must not be empty")
	}
	return nil
}
