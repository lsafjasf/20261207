package memory_test

import (
	"testing"
	"time"

	"memorymerge/internal/memory"
)

func seedTwoFacts(t *testing.T, svc *memory.Service) (string, string) {
	t.Helper()
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	r1 := mustIngest(t, svc, factInput("s1", "e1", "go.mod 声明 Go 1.24", "go", "1.24", at))
	r2 := mustIngest(t, svc, factInput("s2", "e2", "服务用 Go 1.24 标准库构建", "go", "1.24", at))
	return r1.Created[0], r2.Created[0]
}

func TestMergeOperationFlowAndGuards(t *testing.T) {
	svc, _, _ := newTestService(t)
	id1, id2 := seedTwoFacts(t, svc)

	plan, err := svc.PrepareOperation(memory.OperationRequest{
		Type: memory.OpMerge, MemoryIDs: []string{id1, id2},
		CanonicalText: "项目统一使用 Go 1.24 与标准库",
	})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Status != memory.OpStatusPending || plan.Token == "" {
		t.Fatalf("plan not staged: %+v", plan)
	}
	applied, err := svc.ConfirmOperation(plan.ID, plan.Token)
	if err != nil {
		t.Fatal(err)
	}
	if applied.Result.CanonicalID != id1 {
		t.Fatalf("canonical=%s want %s", applied.Result.CanonicalID, id1)
	}
	canonical, _ := svc.GetMemory(id1)
	other, _ := svc.GetMemory(id2)
	if canonical.Text != "项目统一使用 Go 1.24 与标准库" || canonical.Version != 2 || canonical.Occurrences != 2 {
		t.Fatalf("canonical merge state wrong: %+v", canonical)
	}
	if other.Status != memory.StatusMerged || other.MergedInto != id1 {
		t.Fatalf("merged record wrong: %+v", other)
	}

	// Re-confirm with the same token is idempotent.
	again, err := svc.ConfirmOperation(plan.ID, plan.Token)
	if err != nil || again.Result.CanonicalID != id1 {
		t.Fatalf("idempotent confirm failed: %v %+v", err, again)
	}

	// Cross-kind merge is rejected at prepare.
	mustIngest(t, svc, memory.SessionInput{
		SessionID: "s3", Source: "test", GeneratedAt: time.Now(),
		Items: []memory.SummaryItem{{
			ItemID: "p1", Kind: memory.KindPreference, Text: "偏好标准库实现", Topic: "deps", Value: "stdlib",
		}},
	})
	prefMem := svc.ListMemories(memory.Filter{Kind: memory.KindPreference})
	if len(prefMem) != 1 {
		t.Fatalf("preference seed count=%d", len(prefMem))
	}
	_, err = svc.PrepareOperation(memory.OperationRequest{
		Type: memory.OpMerge, MemoryIDs: []string{id1, prefMem[0].ID},
	})
	if code := domainCode(t, err); code != memory.CodeKindMismatch {
		t.Fatalf("cross-kind merge code=%s want kind_mismatch", code)
	}

	// Canceling a pending plan works and cannot be confirmed afterwards.
	c3 := mustIngest(t, svc, factInput("s4", "c1", "取消流程用事实一", "cancel", "v", time.Now())).Created[0]
	c4 := mustIngest(t, svc, factInput("s5", "c2", "取消流程用事实二", "cancel", "v", time.Now())).Created[0]
	cancelPlan, err := svc.PrepareOperation(memory.OperationRequest{
		Type: memory.OpMerge, MemoryIDs: []string{c3, c4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CancelOperation(cancelPlan.ID); err != nil {
		t.Fatal(err)
	}
	_, err = svc.ConfirmOperation(cancelPlan.ID, cancelPlan.Token)
	if code := domainCode(t, err); code != memory.CodeOperationState {
		t.Fatalf("confirm canceled code=%s want operation_state", code)
	}
}

func TestSplitOperationFlow(t *testing.T) {
	svc, _, _ := newTestService(t)
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	bundle := mustIngest(t, svc, memory.SessionInput{
		SessionID: "s1", Source: "cli", GeneratedAt: at,
		Items: []memory.SummaryItem{{
			ItemID: "b1", Kind: memory.KindFact,
			Text: "服务提供 HTTP API，并且所有历史写入 JSON 文件", EventAt: at,
		}},
	})
	srcID := bundle.Created[0]

	// Too few parts rejected.
	_, err := svc.PrepareOperation(memory.OperationRequest{
		Type: memory.OpSplit, MemoryID: srcID,
		Parts: []memory.SplitPart{{Text: "只有一段"}},
	})
	if code := domainCode(t, err); code != memory.CodeInvalidInput {
		t.Fatalf("split parts code=%s", code)
	}

	plan, err := svc.PrepareOperation(memory.OperationRequest{
		Type: memory.OpSplit, MemoryID: srcID,
		Parts: []memory.SplitPart{
			{Text: "服务提供 HTTP API", Topic: "api"},
			{Text: "所有历史写入 JSON 文件", Topic: "json"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	applied, err := svc.ConfirmOperation(plan.ID, plan.Token)
	if err != nil {
		t.Fatal(err)
	}
	if len(applied.Result.NewIDs) != 2 {
		t.Fatalf("new ids=%v", applied.Result.NewIDs)
	}
	src, _ := svc.GetMemory(srcID)
	if src.Status != memory.StatusSplit || len(src.SplitInto) != 2 {
		t.Fatalf("source not split: %+v", src)
	}
	for _, nid := range applied.Result.NewIDs {
		m, err := svc.GetMemory(nid)
		if err != nil {
			t.Fatal(err)
		}
		if m.Status != memory.StatusActive || m.Kind != memory.KindFact || len(m.Sources) != 1 {
			t.Fatalf("split child wrong: %+v", m)
		}
	}
}

func TestOperationExpiry(t *testing.T) {
	svc, clk, _ := newTestService(t)
	id1, id2 := seedTwoFacts(t, svc)
	plan, err := svc.PrepareOperation(memory.OperationRequest{
		Type: memory.OpMerge, MemoryIDs: []string{id1, id2},
	})
	if err != nil {
		t.Fatal(err)
	}
	clk.Advance(11 * time.Minute)
	_, err = svc.ConfirmOperation(plan.ID, plan.Token)
	if code := domainCode(t, err); code != memory.CodeOperationExpired {
		t.Fatalf("expired confirm code=%s want operation_expired", code)
	}
	got, _ := svc.GetOperation(plan.ID)
	if got.Status != memory.OpStatusExpired {
		t.Fatalf("plan status=%s want expired", got.Status)
	}
}

func TestSnapshotDigestAndReload(t *testing.T) {
	svc, _, dir := newTestService(t)
	seedTwoFacts(t, svc)
	snap, err := svc.CreateSnapshot("test-snap")
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Refs) != 2 || snap.Digest != memory.DigestRefs(snap.Refs) {
		t.Fatalf("snapshot digest inconsistent: %+v", snap)
	}
	checks, err := memory.VerifySnapshotLedger(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range checks {
		if !c.OK {
			t.Fatalf("artifact check %s failed: %s", c.ID, c.Detail)
		}
	}

	// Operations and records survive a restart-style reload.
	plan, err := svc.PrepareOperation(memory.OperationRequest{
		Type: memory.OpMerge, MemoryIDs: []string{
			mustIngest(t, svc, factInput("s4", "x1", "另一条", "t", "v", time.Now())).Created[0],
			mustIngest(t, svc, factInput("s5", "x2", "再一条", "t", "v", time.Now())).Created[0],
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ConfirmOperation(plan.ID, plan.Token); err != nil {
		t.Fatal(err)
	}
	fresh, err := memory.New(memory.Config{DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Stats().OperationsApplied != 1 {
		t.Fatalf("reloaded applied ops=%d want 1", fresh.Stats().OperationsApplied)
	}
	if fresh.Stats().Snapshots != 1 {
		t.Fatalf("reloaded snapshots=%d want 1", fresh.Stats().Snapshots)
	}
}
