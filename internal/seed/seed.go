// Package seed 写入一个确定性的演示会议，覆盖重连覆盖与多来源候选场景。
//
// seed 只准备数据与 mock 线索，不替用户做归属决定：没有任何锚点被自动改派。
package seed

import (
	"errors"

	"speakerdesk/domain"
	"speakerdesk/internal/service"
)

// Load 在服务为空时写入演示数据；已有数据则跳过。
func Load(svc *service.Service) error {
	if len(svc.Speakers()) > 0 {
		return nil
	}

	// 三位说话人，使用彼此正交的 mock 声纹向量。
	speakers := []struct {
		sp        domain.Speaker
		embedding []float64
	}{
		{domain.Speaker{ID: "sp-alice", Name: "Alice"}, []float64{1, 0, 0}},
		{domain.Speaker{ID: "sp-bob", Name: "Bob"}, []float64{0, 1, 0}},
		{domain.Speaker{ID: "sp-carol", Name: "Carol"}, []float64{0, 0, 1}},
	}
	for _, item := range speakers {
		if err := svc.AddSpeaker(item.sp, item.embedding); err != nil {
			return err
		}
	}

	// 初次转写。
	first := []domain.Segment{
		{ID: "u1", Text: "我们先同步一下上线节奏。", StartMs: 0, EndMs: 2000},
		{ID: "u2", Text: "我负责网关这边的改造。", StartMs: 2100, EndMs: 4200},
		{ID: "u3", Text: "回归测试安排在周四。", StartMs: 4300, EndMs: 6000},
	}
	if _, err := svc.Ingest(first); err != nil {
		return err
	}

	// 声纹轨道绑定（mock）。
	svc.BindSegmentVoice("u1", []float64{0.95, 0.05, 0.02})
	svc.BindSegmentVoice("u2", []float64{0.04, 0.96, 0.03})
	svc.BindSegmentVoice("u3", []float64{0.45, 0.4, 0.38}) // 混合噪声 -> 低置信

	// 人工归属线索（仍是待确认候选，不自动改派）。
	svc.AddManualHint("u1", "sp-alice")

	// 会议重连：相同 ID 携带新文本/新时间，锚点不会被覆盖。
	reconnected := []domain.Segment{
		{ID: "u1", Text: "我们先同步一下本次上线节奏（重连校正）。", StartMs: 0, EndMs: 2200},
		{ID: "u2", Text: "我负责网关与队列的改造（重连校正）。", StartMs: 2250, EndMs: 4500},
		{ID: "u3", Text: "回归测试安排在周四上午（重连校正）。", StartMs: 4550, EndMs: 6400},
		{ID: "u4", Text: "重连后新增的一句，暂无归属。", StartMs: 6500, EndMs: 8200},
	}
	if _, err := svc.Ingest(reconnected); err != nil {
		return err
	}
	svc.BindSegmentVoice("u4", []float64{0.05, 0.08, 0.92})

	// 为每句生成 mock 候选，全部保持 pending，由用户决定。
	for _, id := range []string{"u1", "u2", "u3", "u4"} {
		if _, err := svc.GenerateCandidates(id, ""); err != nil {
			return errors.Join(errors.New("seed 生成候选失败"), err)
		}
	}
	return nil
}
