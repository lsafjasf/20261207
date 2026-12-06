package analyzer

import (
	"fmt"
	"sort"

	"schemamatrix/internal/model"
)

func (a *Analyzer) buildGate(clients []model.ClientReport) model.Gate {
	recordedAt := a.now()
	blocking := make([]model.BlockingClient, 0)
	sufficient := make([]model.SufficientClient, 0)
	unknownBlocking := 0
	sampleInsufficient := 0
	sourceClients := 0
	for _, client := range clients {
		if client.ContractVersion != a.contracts.Source.Name {
			continue
		}
		sourceClients++
		unknown := countIssues(client.Issues, "unknown_enum")
		ready := client.Compatible && client.SampleCount >= a.observations.MinimumSamples
		if unknown > 0 {
			unknownBlocking++
		}
		if client.SampleCount < a.observations.MinimumSamples {
			sampleInsufficient++
		}
		if ready {
			sufficient = append(sufficient, model.SufficientClient{
				ClientID:         client.ClientID,
				ClientVersion:    client.ClientVersion,
				ContractVersion:  client.ContractVersion,
				SampleCount:      client.SampleCount,
				MinimumSamples:   a.observations.MinimumSamples,
				UnknownEnumCount: unknown,
				Ready:            true,
				Reason:           "样本数量和枚举覆盖均满足强制切换条件",
			})
			continue
		}
		blocking = append(blocking, model.BlockingClient{
			ClientID:         client.ClientID,
			ClientVersion:    client.ClientVersion,
			ContractVersion:  client.ContractVersion,
			SampleCount:      client.SampleCount,
			MinimumSamples:   a.observations.MinimumSamples,
			UnknownEnumCount: unknown,
			Ready:            false,
			Reason:           blockingReason(unknown, client.SampleCount, a.observations.MinimumSamples),
		})
	}
	sort.Slice(blocking, func(i, j int) bool { return blocking[i].ClientID < blocking[j].ClientID })
	sort.Slice(sufficient, func(i, j int) bool { return sufficient[i].ClientID < sufficient[j].ClientID })

	gate := model.Gate{
		TargetContract:    a.contracts.Target.Name,
		ForceRequested:    a.observations.ForceRequested,
		MinimumSamples:    a.observations.MinimumSamples,
		BlockingClients:   blocking,
		SufficientClients: sufficient,
		RecordedAt:        recordedAt,
	}
	gate.Decision = "translation_continues"
	gate.RiskLevel = "low"
	gate.Reason = "未请求强制切换，继续提供 V1 到 V2 的字段翻译"
	if a.observations.ForceRequested {
		if sourceClients == 0 {
			gate.Decision = "defer_forced_switch"
			gate.RiskLevel = "high"
			gate.Reason = "暂缓强制切换：没有旧客户端运行样本，无法证明 V1 到 V2 字段映射可用"
		} else if len(blocking) > 0 {
			gate.Decision = "defer_forced_switch"
			gate.RiskLevel = "high"
			gate.Reason = fmt.Sprintf(
				"暂缓强制切换：%d 个旧客户端未就绪，其中 %d 个存在未知枚举、%d 个样本不足；继续提供 V1 到 V2 的字段映射",
				len(blocking), unknownBlocking, sampleInsufficient,
			)
		} else {
			gate.Decision = "force_switch_ready"
			gate.Reason = "全部旧客户端样本和枚举覆盖达到强制切换条件"
		}
	}
	gate.Evidence = []model.Evidence{
		{
			ID:     "EV-GATE-SAMPLES",
			Kind:   "analysis_check",
			Source: "service.gate",
			At:     recordedAt,
			Check:  "legacy_client_sample_threshold",
			Result: gate.Decision,
			Detail: fmt.Sprintf(
				"最低样本数 %d；就绪客户端 %d；阻断客户端 %d",
				a.observations.MinimumSamples, len(sufficient), len(blocking),
			),
			Data: map[string]any{
				"minimum_samples":             a.observations.MinimumSamples,
				"sufficient_clients":          len(sufficient),
				"blocking_clients":            len(blocking),
				"sample_insufficient_clients": sampleInsufficient,
				"old_client_count":            sourceClients,
			},
		},
		{
			ID:     "EV-GATE-UNKNOWN-ENUM",
			Kind:   "analysis_check",
			Source: "service.gate",
			At:     recordedAt,
			Check:  "unknown_enum_without_default",
			Result: "passed",
			Detail: "未发现未知枚举；没有字段被替换为默认值",
			Data: map[string]any{
				"unknown_enum_blocking_clients": unknownBlocking,
			},
		},
	}
	if unknownBlocking > 0 {
		gate.Evidence[1].Result = "blocked"
		gate.Evidence[1].Detail = "未知枚举保留为失败证据，不写入默认枚举值"
	}
	return gate
}

func blockingReason(unknown, samples, minimum int) string {
	switch {
	case unknown > 0 && samples < minimum:
		return fmt.Sprintf("未知枚举 %d 个，且旧客户端样本只有 %d 条", unknown, samples)
	case unknown > 0:
		return fmt.Sprintf("存在 %d 个未知枚举，强制切换会丢失字段语义", unknown)
	case samples < minimum:
		return fmt.Sprintf("旧客户端样本 %d 条，少于门槛 %d 条", samples, minimum)
	default:
		return "客户端存在高严重度兼容问题"
	}
}
