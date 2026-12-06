// Package mockassert 是本地 mock 的断言结果来源。
//
// 真实系统里这些结果来自测试运行器；本服务不执行外部进程，
// 所有逐测试断言结果都从这个确定性的本地 mock 取得。
// mock 原样保留 pass/fail/timeout 三种状态，调用方不得在别处把超时改判为通过。
package mockassert

import (
	"errors"
	"fmt"

	"mutriage/domain"
)

// ErrNoMockData 表示 mock 中没有为该变异体与测试版本准备断言结果。
var ErrNoMockData = errors.New("mockassert: no assertion data for mutant/test version")

// Scenario 是一条预置的 mock 场景：某变异体在某测试版本下的逐测试结果。
type Scenario struct {
	MutantID    string
	TestVersion string
	Results     []domain.TestResult
}

// Source 是线程不安全的确定性 mock 数据源，由上层 service 串行访问。
type Source struct {
	scenarios map[string][]domain.TestResult
}

func key(mutantID, testVersion string) string {
	return mutantID + "@" + testVersion
}

// New 用预置场景构建 mock 源。
func New(scenarios ...Scenario) *Source {
	s := &Source{scenarios: make(map[string][]domain.TestResult, len(scenarios))}
	for _, sc := range scenarios {
		s.scenarios[key(sc.MutantID, sc.TestVersion)] = cloneResults(sc.Results)
	}
	return s
}

// RunMutant 返回某变异体在给定测试版本下的断言结果副本。
func (s *Source) RunMutant(mutantID, testVersion string) ([]domain.TestResult, error) {
	results, ok := s.scenarios[key(mutantID, testVersion)]
	if !ok {
		return nil, fmt.Errorf("%w: %s @ %s", ErrNoMockData, mutantID, testVersion)
	}
	return cloneResults(results), nil
}

// HasScenario 报告 mock 是否包含指定场景。
func (s *Source) HasScenario(mutantID, testVersion string) bool {
	_, ok := s.scenarios[key(mutantID, testVersion)]
	return ok
}

func cloneResults(in []domain.TestResult) []domain.TestResult {
	out := make([]domain.TestResult, len(in))
	copy(out, in)
	return out
}
