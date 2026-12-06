package service_test

import (
	"path/filepath"
	"testing"
	"time"

	"speakerdesk/domain"
	"speakerdesk/internal/seed"
	"speakerdesk/internal/service"
)

func newTestService(t *testing.T) *service.Service {
	t.Helper()
	dir := t.TempDir()
	svc, err := service.New(service.Config{
		StatePath:     filepath.Join(dir, "state.json"),
		RevisionsPath: filepath.Join(dir, "revisions.json"),
		DefaultTTL:    time.Minute,
	})
	if err != nil {
		t.Fatalf("创建服务失败: %v", err)
	}
	return svc
}

func TestReconnectDoesNotOverwriteAnchor(t *testing.T) {
	svc := newTestService(t)
	if err := seed.Load(svc); err != nil {
		t.Fatal(err)
	}

	cp, err := svc.CreateCheckpoint("改派前检查点")
	if err != nil {
		t.Fatal(err)
	}
	lease, err := svc.AcquireLease("utterance:u1", "operator", time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	rev, err := svc.Reassign(service.ReassignRequest{
		UtteranceID:  "u1",
		SpeakerID:    "sp-alice",
		LeaseID:      lease.ID,
		Holder:       "operator",
		CheckpointID: cp.ID,
		Reason:       "确认人工归属",
		Source:       domain.SourceManual,
	})
	if err != nil {
		t.Fatalf("改派失败: %v", err)
	}
	if rev.FromStatus != domain.AnchorUnassigned || rev.ToSpeakerID != "sp-alice" {
		t.Fatalf("修订应保留旧值: %+v", rev)
	}

	// 重连再次覆盖 u1 文本。
	if _, err := svc.Ingest([]domain.Segment{{
		ID: "u1", Text: "重连后的又一次校正", StartMs: 10, EndMs: 2300,
	}}); err != nil {
		t.Fatal(err)
	}
	u, err := svc.Utterance("u1")
	if err != nil {
		t.Fatal(err)
	}
	if u.Text != "重连后的又一次校正" {
		t.Fatal("文本应被新转写覆盖")
	}
	if u.Anchor.SpeakerID != "sp-alice" {
		t.Fatalf("锚点不应被重连覆盖: %+v", u.Anchor)
	}
}

func TestReassignRequiresValidLeaseAndCheckpoint(t *testing.T) {
	svc := newTestService(t)
	_ = seed.Load(svc)

	_, err := svc.Reassign(service.ReassignRequest{
		UtteranceID: "u1",
		SpeakerID:   "sp-alice",
		Holder:      "operator",
	})
	if err == nil {
		t.Fatal("缺少租约时改派必须失败")
	}

	lease, _ := svc.AcquireLease("utterance:u1", "operator", time.Minute)
	_, err = svc.Reassign(service.ReassignRequest{
		UtteranceID: "u1",
		SpeakerID:   "sp-alice",
		LeaseID:     lease.ID,
		Holder:      "operator",
	})
	if err == nil {
		t.Fatal("缺少检查点时改派必须失败")
	}
}

func TestLowConfidenceStaysUnassignedAndCheckpointRestores(t *testing.T) {
	svc := newTestService(t)
	_ = seed.Load(svc)

	// 候选生成后没有任何自动改派：u3 低置信，必须保持未归属。
	u3, err := svc.Utterance("u3")
	if err != nil {
		t.Fatal(err)
	}
	if u3.Anchor.Status != domain.AnchorUnassigned {
		t.Fatalf("低置信发言应保持未归属: %+v", u3.Anchor)
	}

	cp, _ := svc.CreateCheckpoint("初始快照")
	lease, _ := svc.AcquireLease("utterance:u3", "operator", time.Minute)
	if _, err := svc.Reassign(service.ReassignRequest{
		UtteranceID:  "u3",
		SpeakerID:    "sp-carol",
		LeaseID:      lease.ID,
		Holder:       "operator",
		CheckpointID: cp.ID,
		Reason:       "人工裁定",
		Source:       domain.SourceManual,
	}); err != nil {
		t.Fatal(err)
	}

	revs, err := svc.RestoreCheckpoint(cp.ID, "operator", "回滚误操作")
	if err != nil {
		t.Fatalf("回滚失败: %v", err)
	}
	if len(revs) != 1 {
		t.Fatalf("应只记录受影响句的 1 条修订，实际 %d", len(revs))
	}
	u3, _ = svc.Utterance("u3")
	if u3.Anchor.Status != domain.AnchorUnassigned {
		t.Fatalf("回滚后应恢复未归属: %+v", u3.Anchor)
	}

	// 检查点不可重复回滚。
	if _, err := svc.RestoreCheckpoint(cp.ID, "operator", "再次回滚"); err == nil {
		t.Fatal("已回滚的检查点必须拒绝再次使用")
	}
}

func TestSummariesRecomputeOnlyForAffectedSpeakers(t *testing.T) {
	svc := newTestService(t)
	_ = seed.Load(svc)
	cp, _ := svc.CreateCheckpoint("cp")
	lease, _ := svc.AcquireLease("utterance:u4", "operator", time.Minute)

	if _, err := svc.Reassign(service.ReassignRequest{
		UtteranceID:  "u4",
		SpeakerID:    "sp-carol",
		LeaseID:      lease.ID,
		Holder:       "operator",
		CheckpointID: cp.ID,
		Reason:       "人工确认",
		Source:       domain.SourceManual,
	}); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, sum := range svc.Summaries() {
		if sum.SpeakerID == "sp-carol" {
			found = true
			if sum.Utterances != 1 {
				t.Fatalf("carol 摘要应只含 1 句: %+v", sum)
			}
		}
	}
	if !found {
		t.Fatal("改派后应出现 carol 的增量摘要")
	}
}

func TestStatePersistsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	cfg := service.Config{
		StatePath:     filepath.Join(dir, "state.json"),
		RevisionsPath: filepath.Join(dir, "revisions.json"),
		DefaultTTL:    time.Minute,
	}
	svc, err := service.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_ = seed.Load(svc)
	cp, _ := svc.CreateCheckpoint("cp")
	lease, _ := svc.AcquireLease("utterance:u2", "operator", time.Minute)
	_, err = svc.Reassign(service.ReassignRequest{
		UtteranceID:  "u2",
		SpeakerID:    "sp-bob",
		LeaseID:      lease.ID,
		Holder:       "operator",
		CheckpointID: cp.ID,
		Reason:       "确认",
		Source:       domain.SourceManual,
	})
	if err != nil {
		t.Fatal(err)
	}

	reloaded, err := service.New(cfg)
	if err != nil {
		t.Fatalf("重启加载失败: %v", err)
	}
	u2, _ := reloaded.Utterance("u2")
	if u2.Anchor.SpeakerID != "sp-bob" {
		t.Fatalf("重启后锚点丢失: %+v", u2.Anchor)
	}
	if len(reloaded.Revisions()) != 1 {
		t.Fatalf("修订记录应从 JSON 恢复，实际 %d 条", len(reloaded.Revisions()))
	}
	if len(reloaded.Leases()) != 1 {
		t.Fatalf("租约应随状态持久化，实际 %d 条", len(reloaded.Leases()))
	}
	if len(reloaded.Checkpoints()) != 1 {
		t.Fatalf("检查点应随状态持久化，实际 %d 条", len(reloaded.Checkpoints()))
	}
}

func TestMockCandidatesNeverAutoAssign(t *testing.T) {
	svc := newTestService(t)
	_ = seed.Load(svc)
	for _, u := range svc.Utterances() {
		if u.Anchor.Status == domain.AnchorAssigned {
			t.Fatalf("seed 与 mock 不得自动改派，%s 已被归属", u.ID)
		}
		for _, c := range u.Candidates {
			if c.Status != domain.CandPending {
				t.Fatalf("候选初始必须 pending: %+v", c)
			}
		}
	}
	batches := svc.Batches()
	if len(batches) != 4 {
		t.Fatalf("应记录 4 个候选批次，实际 %d", len(batches))
	}
}
