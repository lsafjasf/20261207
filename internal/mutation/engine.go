// Package mutation 登记变异体并结合本地 mock 断言结果给出判定。
package mutation

import (
	"errors"
	"fmt"
	"sort"

	"mutriage/domain"
	"mutriage/internal/mockassert"
)

// 常见错误。
var (
	ErrMutantNotFound = errors.New("mutation: mutant not found")
	ErrDuplicateID    = errors.New("mutation: mutant id already exists")
)

// Engine 持有变异体与其全部执行结果。
type Engine struct {
	mutants map[string]domain.Mutant
	// results 按变异体 ID 保存历次执行，元素顺序即运行先后。
	results map[string][]domain.MutationResult
}

// New 创建空引擎。
func New() *Engine {
	return &Engine{
		mutants: make(map[string]domain.Mutant),
		results: make(map[string][]domain.MutationResult),
	}
}

// Load 用持久化变异体与执行结果重建引擎，调用前引擎必须为空。
func (e *Engine) Load(mutants []domain.Mutant,
	results map[string][]domain.MutationResult) error {
	for _, m := range mutants {
		if err := e.Add(m); err != nil {
			return err
		}
	}
	for id, history := range results {
		e.results[id] = append([]domain.MutationResult(nil), history...)
	}
	return nil
}

// Add 登记一个变异体。
func (e *Engine) Add(m domain.Mutant) error {
	if _, exists := e.mutants[m.ID]; exists {
		return fmt.Errorf("%w: %s", ErrDuplicateID, m.ID)
	}
	e.mutants[m.ID] = m
	return nil
}

// Get 取回变异体。
func (e *Engine) Get(id string) (domain.Mutant, error) {
	m, ok := e.mutants[id]
	if !ok {
		return domain.Mutant{}, fmt.Errorf("%w: %s", ErrMutantNotFound, id)
	}
	return m, nil
}

// List 返回全部变异体，按 ID 排序，保证输出稳定。
func (e *Engine) List() []domain.Mutant {
	out := make([]domain.Mutant, 0, len(e.mutants))
	for _, m := range e.mutants {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ListByChange 返回某次变更下的变异体，按 ID 排序。
func (e *Engine) ListByChange(changeID string) []domain.Mutant {
	out := make([]domain.Mutant, 0)
	for _, m := range e.mutants {
		if m.ChangeID == changeID {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Run 通过本地 mock 取得断言结果并判定，结果计入历史。
//
// mock 缺失场景时返回错误，绝不凭空捏造通过结果。
func (e *Engine) Run(mutantID string, run domain.Run,
	src *mockassert.Source) (domain.MutationResult, error) {
	if _, err := e.Get(mutantID); err != nil {
		return domain.MutationResult{}, err
	}
	results, err := src.RunMutant(mutantID, run.TestVersion)
	if err != nil {
		return domain.MutationResult{}, err
	}
	verdict := domain.VerdictFromResults(results)
	record := domain.MutationResult{
		MutantID: mutantID,
		Run:      run,
		Results:  results,
		Verdict:  verdict,
	}
	e.results[mutantID] = append(e.results[mutantID], record)
	return record, nil
}

// History 返回某变异体的全部执行结果，按运行编号升序。
func (e *Engine) History(mutantID string) ([]domain.MutationResult, error) {
	if _, err := e.Get(mutantID); err != nil {
		return nil, err
	}
	history := append([]domain.MutationResult(nil), e.results[mutantID]...)
	sort.Slice(history, func(i, j int) bool {
		return history[i].Run.Number < history[j].Run.Number
	})
	return history, nil
}

// Latest 返回某变异体最近一次执行结果；尚未执行时 ok 为 false。
func (e *Engine) Latest(mutantID string) (domain.MutationResult, bool, error) {
	history, err := e.History(mutantID)
	if err != nil {
		return domain.MutationResult{}, false, err
	}
	if len(history) == 0 {
		return domain.MutationResult{}, false, nil
	}
	return history[len(history)-1], true, nil
}

// AllLatest 返回每个变异体的最近一次执行结果。
func (e *Engine) AllLatest() []domain.MutationResult {
	out := make([]domain.MutationResult, 0, len(e.mutants))
	for id := range e.mutants {
		if latest, ok := latestOf(e.results[id]); ok {
			out = append(out, latest)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].MutantID < out[j].MutantID })
	return out
}

func latestOf(history []domain.MutationResult) (domain.MutationResult, bool) {
	if len(history) == 0 {
		return domain.MutationResult{}, false
	}
	latest := history[0]
	for _, r := range history[1:] {
		if r.Run.Number > latest.Run.Number {
			latest = r
		}
	}
	return latest, true
}
