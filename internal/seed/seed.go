// Package seed 写入确定性的变异测试分诊演示数据。
//
// 数据刻意覆盖三类容易被高覆盖率掩盖的情形：
//   - 存活变异：所有测试都通过，说明断言没有真正约束该行为；
//   - 仅超时变异：只有 timeout 没有 fail，不能算作被杀死；
//   - 被杀死变异：存在真实 fail，作为对照。
//
// 另含一个文件的第二个版本，演示历史覆盖率快照与未覆盖路径按版本保留。
package seed

import (
	"time"

	"mutriage/domain"
	"mutriage/internal/mockassert"
	"mutriage/internal/service"
)

// 固定时钟，保证演示与测试结果可复现。
var baseTime = time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)

const (
	v1 = "v1"
	v2 = "v2"

	testV1 = "test-2026.12.01"
	testV2 = "test-2026.12.05"

	pricing = "internal/pricing/discount.go"
	auth    = "internal/auth/ratelimit.go"

	shaPricing1 = "sha-pricing-1111"
	shaPricing2 = "sha-pricing-2222"
	shaAuth1    = "sha-auth-1111"
)

// Clock 返回基于固定起点、按调用次数推进的时钟。
func Clock() func() time.Time {
	step := 0
	return func() time.Time {
		step++
		return baseTime.Add(time.Duration(step) * time.Minute)
	}
}

// MockScenarios 构造本地 mock 的全部断言场景。
func MockScenarios() []mockassert.Scenario {
	ms := func(mutantID, version string, results ...domain.TestResult) mockassert.Scenario {
		return mockassert.Scenario{MutantID: mutantID, TestVersion: version, Results: results}
	}
	pass := func(id string) domain.TestResult {
		return domain.TestResult{TestID: id, Status: domain.StatusPass, Duration: 10 * time.Millisecond}
	}
	fail := func(id, msg string) domain.TestResult {
		return domain.TestResult{TestID: id, Status: domain.StatusFail, Duration: 12 * time.Millisecond, Message: msg}
	}
	timeout := func(id string) domain.TestResult {
		return domain.TestResult{TestID: id, Status: domain.StatusTimeout, Duration: 2 * time.Second, Message: "test deadline exceeded"}
	}

	return []mockassert.Scenario{
		// pricing v1
		ms("m-boundary", testV1, pass("t-discount-basic"), pass("t-discount-bulk")),
		ms("m-threshold", testV1, pass("t-discount-basic"), timeout("t-discount-bulk")),
		ms("m-round", testV1, pass("t-discount-basic"), fail("t-discount-bulk", "expected rounded total")),
		// auth v1
		ms("m-limit", testV1, pass("t-rate-allow"), pass("t-rate-deny")),
		ms("m-window", testV1, pass("t-rate-allow"), timeout("t-rate-deny")),
		// pricing v2 第二轮测试版本
		ms("m-boundary", testV2, pass("t-discount-basic"), pass("t-discount-bulk"), fail("t-discount-edge", "boundary not asserted")),
		ms("m-threshold", testV2, pass("t-discount-basic"), pass("t-discount-bulk")),
		ms("m-boundary-v2", testV2, pass("t-discount-basic"), fail("t-discount-edge", "boundary not asserted")),
	}
}

// Load 把完整演示场景灌入服务；调用方通常随后执行 svc.Save()。
func Load(svc *service.Service) error {
	pricingV1 := domain.FileVersion{Path: pricing, Version: v1, SHA256: shaPricing1}
	pricingV2 := domain.FileVersion{Path: pricing, Version: v2, SHA256: shaPricing2}
	authV1 := domain.FileVersion{Path: auth, Version: v1, SHA256: shaAuth1}

	// 变更登记（按文件版本）。
	if err := svc.RegisterChange(domain.Change{
		ID: "chg-1", File: pricingV1, ChangedAt: baseTime,
		Lines:   []domain.LineRange{{Start: 12, End: 18}, {Start: 24, End: 24}},
		Summary: "折扣计算边界调整",
	}); err != nil {
		return err
	}
	if err := svc.RegisterChange(domain.Change{
		ID: "chg-2", File: authV1, ChangedAt: baseTime,
		Lines:   []domain.LineRange{{Start: 30, End: 35}},
		Summary: "限流窗口逻辑",
	}); err != nil {
		return err
	}

	mutants := []domain.Mutant{
		{ID: "m-boundary", ChangeID: "chg-1", File: pricingV1, Line: 14, Kind: "boundary", Original: ">", Mutated: ">="},
		{ID: "m-threshold", ChangeID: "chg-1", File: pricingV1, Line: 17, Kind: "constant", Original: "100", Mutated: "101"},
		{ID: "m-round", ChangeID: "chg-1", File: pricingV1, Line: 24, Kind: "rounding", Original: "RoundHalfEven", Mutated: "RoundHalfUp"},
		{ID: "m-limit", ChangeID: "chg-2", File: authV1, Line: 32, Kind: "comparison", Original: ">=", Mutated: ">"},
		{ID: "m-window", ChangeID: "chg-2", File: authV1, Line: 34, Kind: "constant", Original: "60", Mutated: "59"},
	}
	for _, m := range mutants {
		if err := svc.AddMutant(m); err != nil {
			return err
		}
	}

	// 第一轮运行。
	run1, err := svc.StartRun(testV1, "baseline mutation run")
	if err != nil {
		return err
	}
	if _, _, err := svc.RunAll(run1.Number); err != nil {
		return err
	}

	// 覆盖率：pricing 高覆盖但仍漏行；auth 覆盖缺口更大。
	if _, _, err := svc.RecordCoverage(pricingV1, run1.Number, []int{12, 13, 14, 15, 16, 17}); err != nil {
		return err
	}
	if _, _, err := svc.RecordCoverage(authV1, run1.Number, []int{30, 31, 32}); err != nil {
		return err
	}

	// 为存活/仅超时变异建立分诊记录。
	for _, id := range []string{"m-boundary", "m-threshold", "m-limit", "m-window"} {
		if _, err := svc.OpenTriage(id); err != nil {
			return err
		}
	}

	// 第二个文件版本：补了边界测试后重跑，历史快照仍保留 v1。
	if err := svc.RegisterChange(domain.Change{
		ID: "chg-3", File: pricingV2, ChangedAt: baseTime.Add(time.Hour),
		Lines:   []domain.LineRange{{Start: 14, End: 14}},
		Summary: "修复折扣边界断言",
	}); err != nil {
		return err
	}
	v2Mutant := domain.Mutant{ID: "m-boundary", ChangeID: "chg-3", File: pricingV2,
		Line: 14, Kind: "boundary", Original: ">", Mutated: ">="}
	v2Mutant.ID = "m-boundary-v2"
	if err := svc.AddMutant(v2Mutant); err != nil {
		return err
	}

	run2, err := svc.StartRun(testV2, "rerun after adding edge assertion")
	if err != nil {
		return err
	}
	if _, _, err := svc.RunAll(run2.Number); err != nil {
		return err
	}
	if _, _, err := svc.RecordCoverage(pricingV2, run2.Number, []int{14}); err != nil {
		return err
	}
	return nil
}
