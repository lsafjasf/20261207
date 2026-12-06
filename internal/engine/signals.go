package engine

import (
	"fmt"

	"flaky-evidence/internal/model"
	"flaky-evidence/internal/version"
)

func buildSignals(f model.Fluctuation, p model.Profile, fingerprint string) []string {
	passPct := 0.0
	if f.Count > 0 {
		passPct = float64(f.Passed) * 100 / float64(f.Count)
	}
	signals := []string{
		fmt.Sprintf("多次运行对比：共 %d 次，通过 %d，失败 %d，通过率 %.0f%%", f.Count, f.Passed, f.Failed, passPct),
		fmt.Sprintf("输入/随机数据波动：random_value 区间 [%.4f, %.4f]（均值 %.4f），%d/%d 次触发 random_data",
			f.RandomValue.Min, f.RandomValue.Max, f.RandomValue.Avg, f.CauseCounts[model.CauseRandomData], f.Count),
		fmt.Sprintf("时钟/时序波动：实测耗时区间 [%.2f, %.2f]ms（均值 %.2fms），%d/%d 次超过 deadline 触发 timing",
			f.ObservedMS.Min, f.ObservedMS.Max, f.ObservedMS.Avg, f.CauseCounts[model.CauseTiming], f.Count),
		fmt.Sprintf("共享资源锁竞争：获取等待区间 [%.2f, %.2f]ms（均值 %.2fms），%d/%d 次在预算内未获取锁触发 lock_contention",
			f.LockWaitMS.Min, f.LockWaitMS.Max, f.LockWaitMS.Avg, f.CauseCounts[model.CauseLockContention], f.Count),
	}
	switch {
	case f.Passed == f.Count:
		signals = append(signals, "判定：全部运行通过 → stable_pass；这不是对未来代码的永久保证，结论仅对本次绑定的代码版本有效。")
	case f.Passed == 0:
		signals = append(signals, "判定：全部运行失败 → stable_fail（确定性失败，不是随机波动）；应先修复代码或画像。")
	default:
		signals = append(signals, "判定：通过与失败混合 → flaky（波动证据如上）。偶发失败不得自动标记为通过；请查看失败尝试的最小复现，或由人工记录 disposition。")
	}
	signals = append(signals, fmt.Sprintf("代码版本绑定：fingerprint=%s；代码变化后旧结论自动 stale/expired，重复运行必须绑定同一代码版本并保留新历史快照。",
		version.ShortFingerprint(fingerprint)))
	return signals
}

func classifyVerdict(passed, total int) (verdict string, autoPass bool, requiresManualReview bool) {
	switch {
	case total == 0:
		return "pending", false, true
	case passed == total:
		return "stable_pass", true, false
	case passed == 0:
		return "stable_fail", false, false
	default:
		return "flaky", false, true
	}
}
