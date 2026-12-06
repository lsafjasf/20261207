package probe

import (
	"fmt"
	"strings"

	"flaky-evidence/internal/model"
)

const ReproNotes = "随机轴由种子确定、可精确复现；时钟与锁轴受调度影响，重放用于确认波动来源，不要求耗时数值完全一致。"

// BuildRepro turns a failed attempt into a minimal, seed-addressed recipe.
func BuildRepro(att model.Attempt, target, replayCommand string) *model.Reproduction {
	sample := att.Input.RawSample
	req := att.Input.Request
	steps := []string{
		fmt.Sprintf("固定 campaign seed=%d 与 attempt=%d，派生该次随机种子 seed=%d", req.CampaignSeed, att.Index, att.Input.Seed),
		"本地 mock 按同一 Profile 生成随机值、计划延迟和锁持有时长",
		fmt.Sprintf("以 deadline=%dms、lock_budget=%dms 重新执行 %s", req.Profile.DeadlineMS, req.Profile.LockBudgetMS, target),
		fmt.Sprintf("核对失败轴：%s", strings.Join(att.Causes, ", ")),
		fmt.Sprintf("该次样本 random_value=%.6f delay_ms=%d lock_hold_ms=%d", sample.RandomValue, sample.DelayMS, sample.LockHoldMS),
	}
	return &model.Reproduction{
		Title:         fmt.Sprintf("最小复现：%s 第 %d 次尝试", target, att.Index),
		Target:        target,
		Kind:          "seeded_mock_probe",
		Seed:          att.Input.Seed,
		Profile:       req.Profile.Clone(),
		FailedCauses:  append([]string(nil), att.Causes...),
		Steps:         steps,
		ReplayCommand: replayCommand,
		Minimal:       true,
		Notes:         ReproNotes,
	}
}
