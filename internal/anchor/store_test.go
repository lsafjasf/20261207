package anchor

import (
	"testing"
	"time"

	"speakerdesk/domain"
)

func fakeClock() (func() time.Time, *time.Time) {
	t := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	return func() time.Time { return t }, &t
}

func TestIngestKeepsAnchorOnReconnect(t *testing.T) {
	now, _ := fakeClock()
	s := New()
	s.AddSpeaker(domain.Speaker{ID: "sp1", Name: "A"})

	res := s.Ingest([]domain.Segment{{ID: "u1", Text: "旧文本", StartMs: 0, EndMs: 1000}}, now())
	if res.Created != 1 {
		t.Fatalf("首次摄入应创建 1 句，实际 %d", res.Created)
	}

	old, next, err := s.Reassign("u1", "sp1", domain.SourceManual, 0.95, now())
	if err != nil {
		t.Fatalf("改派失败: %v", err)
	}
	if old.Status != domain.AnchorUnassigned || next.SpeakerID != "sp1" {
		t.Fatalf("改派结果异常: %+v -> %+v", old, next)
	}

	// 重连后相同 ID 携带新文本/时间。
	res = s.Ingest([]domain.Segment{{ID: "u1", Text: "新文本", StartMs: 50, EndMs: 1200}}, now())
	if res.Updated != 1 || res.Created != 0 {
		t.Fatalf("重连应更新 1 句，实际 %+v", res)
	}
	u, _ := s.Get("u1")
	if u.Text != "新文本" || u.StartMs != 50 {
		t.Fatalf("文本/时间应被新转写覆盖: %+v", u)
	}
	if u.Anchor.SpeakerID != "sp1" || u.Anchor.Status != domain.AnchorAssigned {
		t.Fatalf("重连不得覆盖锚点: %+v", u.Anchor)
	}
}

func TestReassignRejectsUnknownSpeaker(t *testing.T) {
	s := New()
	s.Ingest([]domain.Segment{{ID: "u1", Text: "x", StartMs: 0, EndMs: 10}}, time.Now())
	if _, _, err := s.Reassign("u1", "ghost", domain.SourceManual, 1, time.Now()); err != ErrSpeakerUnknown {
		t.Fatalf("未知说话人应报错，实际 %v", err)
	}
}

func TestSnapshotRestore(t *testing.T) {
	now := time.Now()
	s := New()
	s.AddSpeaker(domain.Speaker{ID: "sp1", Name: "A"})
	s.Ingest([]domain.Segment{{ID: "u1", Text: "x", StartMs: 0, EndMs: 10}}, now)
	snap := s.Snapshot()

	if _, _, err := s.Reassign("u1", "sp1", domain.SourceManual, 0.9, now); err != nil {
		t.Fatal(err)
	}
	affected := s.Restore(snap, now)
	if len(affected) != 1 || affected[0] != "u1" {
		t.Fatalf("回滚应影响 u1，实际 %v", affected)
	}
	u, _ := s.Get("u1")
	if u.Anchor.Status != domain.AnchorUnassigned {
		t.Fatalf("回滚后应为未归属: %+v", u.Anchor)
	}
}
