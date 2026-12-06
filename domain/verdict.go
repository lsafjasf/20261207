package domain

// VerdictFromResults 根据逐测试的真实结果判定变异体命运。
//
// 规则：
//   - 任一测试 fail（真实失败）才算 killed；
//   - 只有 timeout、没有 fail 时记为 timeout_only，不能算杀死；
//   - 全部 pass 记为 survived；
//   - 没有任何结果记为 not_run。
//
// 未知状态会被忽略；若结果里全是未知状态则按 not_run 处理。
func VerdictFromResults(results []TestResult) MutantStatus {
	if len(results) == 0 {
		return MutantNotRun
	}
	hasFail := false
	hasTimeout := false
	hasPass := false
	for _, r := range results {
		switch r.Status {
		case StatusFail:
			hasFail = true
		case StatusTimeout:
			hasTimeout = true
		case StatusPass:
			hasPass = true
		}
	}
	switch {
	case hasFail:
		return MutantKilled
	case hasTimeout && !hasPass:
		return MutantTimeoutOnly
	case hasTimeout:
		// 其余测试通过但存在超时：没有真实失败，仍不能判定杀死。
		return MutantTimeoutOnly
	case hasPass:
		return MutantSurvived
	default:
		return MutantNotRun
	}
}

// CountByVerdict 统计一批变异结果中各判定的数量。
func CountByVerdict(results []MutationResult) (killed, survived, timeoutOnly, notRun int) {
	for _, r := range results {
		switch r.Verdict {
		case MutantKilled:
			killed++
		case MutantSurvived:
			survived++
		case MutantTimeoutOnly:
			timeoutOnly++
		default:
			notRun++
		}
	}
	return
}

// WeaknessScore 计算单个文件版本的薄弱度评分。
//
// 评分由两部分组成：
//   - 变异存活率（含仅超时，因为它们同样未被真正杀死）占比，权重 0.7；
//   - 覆盖率缺口（1 - 覆盖率），权重 0.3。
//
// 没有变异体时只反映覆盖率缺口。
func WeaknessScore(total, survived, timeoutOnly int, coveragePct float64) float64 {
	coverageGap := 1.0 - clamp01(coveragePct)
	if total <= 0 {
		return coverageGap
	}
	survivalRate := float64(survived+timeoutOnly) / float64(total)
	return 0.7*survivalRate + 0.3*coverageGap
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
