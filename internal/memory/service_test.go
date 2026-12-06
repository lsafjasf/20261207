package memory_test

import (
	"testing"
	"time"

	"memorymerge/internal/memory"
)

type manualClock struct{ t time.Time }

func (c *manualClock) Now() time.Time          { return c.t }
func (c *manualClock) Advance(d time.Duration) { c.t = c.t.Add(d) }

func newTestService(t *testing.T) (*memory.Service, *manualClock, string) {
	t.Helper()
	dir := t.TempDir()
	clk := &manualClock{t: time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)}
	svc, err := memory.New(memory.Config{DataDir: dir, Clock: clk.Now})
	if err != nil {
		t.Fatalf("New service: %v", err)
	}
	return svc, clk, dir
}

func factInput(session, item, text, topic, value string, at time.Time) memory.SessionInput {
	return memory.SessionInput{
		SessionID:   session,
		Source:      "test",
		GeneratedAt: at,
		Items: []memory.SummaryItem{{
			ItemID: item, Kind: memory.KindFact, Text: text, Topic: topic, Value: value, EventAt: at,
		}},
	}
}

func mustIngest(t *testing.T, svc *memory.Service, in memory.SessionInput) *memory.IngestResult {
	t.Helper()
	res, err := svc.IngestSession(in)
	if err != nil {
		t.Fatalf("IngestSession(%s): %v", in.SessionID, err)
	}
	return res
}

func domainCode(t *testing.T, err error) string {
	t.Helper()
	de, ok := memory.AsDomainError(err)
	if !ok {
		t.Fatalf("expected DomainError, got %T: %v", err, err)
	}
	return de.Code
}

func TestDedupAcrossSourcesAndEventIdempotency(t *testing.T) {
	svc, _, _ := newTestService(t)
	at := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	text := "项目使用 Go 1.24 标准库"

	first := mustIngest(t, svc, factInput("s1", "i1", text, "go", "1.24", at))
	if len(first.Created) != 1 {
		t.Fatalf("first ingest created=%d want 1", len(first.Created))
	}
	memID := first.Created[0]

	// Same statement narrated by another source/time: content fingerprint merges.
	second := mustIngest(t, svc, factInput("s2", "i2", "  项目使用 Go 1.24 标准库 。 ", "go", "1.24", at.Add(2*time.Hour)))
	if len(second.Created) != 0 || len(second.Deduped) != 1 || !second.Deduped[0].Repeated {
		t.Fatalf("second ingest should dedup by fingerprint: %+v", second)
	}
	mem, err := svc.GetMemory(memID)
	if err != nil {
		t.Fatal(err)
	}
	if mem.Occurrences != 2 || len(mem.Sources) != 2 {
		t.Fatalf("occurrences=%d sources=%d want 2/2", mem.Occurrences, len(mem.Sources))
	}

	// Redelivering the exact same event (session+item) is idempotent.
	again := mustIngest(t, svc, factInput("s1", "i1", text, "go", "1.24", at))
	if len(again.Deduped) != 1 || !again.Deduped[0].Idempotent {
		t.Fatalf("redelivery should be idempotent: %+v", again.Deduped)
	}
	mem, _ = svc.GetMemory(memID)
	if mem.Occurrences != 2 || len(mem.Sources) != 2 {
		t.Fatalf("idempotent redelivery changed counts: occ=%d sources=%d", mem.Occurrences, len(mem.Sources))
	}
	if got := svc.Stats().Memories; got != 1 {
		t.Fatalf("memory count=%d want 1", got)
	}
}

func TestKindSeparationAndNoAutomaticPromotion(t *testing.T) {
	svc, _, _ := newTestService(t)
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	due := at.Add(7 * 24 * time.Hour)

	in := memory.SessionInput{
		SessionID: "s-task", Source: "cli", GeneratedAt: at,
		Items: []memory.SummaryItem{
			{ItemID: "t1", Kind: memory.KindTask, Text: "本周完成回放核对", EventAt: at, DueAt: &due},
			{ItemID: "f1", Kind: memory.KindFact, Text: "服务只依赖标准库", EventAt: at},
		},
	}
	mustIngest(t, svc, in)

	tasks := svc.ListMemories(memory.Filter{Kind: memory.KindTask})
	facts := svc.ListMemories(memory.Filter{Kind: memory.KindFact})
	if len(tasks) != 1 || !tasks[0].Temporary || tasks[0].ExpiresAt == nil {
		t.Fatalf("task record wrong: %+v", tasks)
	}
	if len(facts) != 1 {
		t.Fatalf("fact records=%d want 1", len(facts))
	}

	// No ingestion path promotes the task: the task is still a task.
	if got := svc.ListMemories(memory.Filter{Kind: memory.KindPreference}); len(got) != 0 {
		t.Fatalf("task was auto-promoted: %+v", got)
	}

	// Promotion requires prepare + correct token confirm.
	plan, err := svc.PrepareOperation(memory.OperationRequest{
		Type: memory.OpPromote, MemoryID: tasks[0].ID, TargetKind: memory.KindPreference,
		CanonicalText: "回放核对是每周固定流程",
	})
	if err != nil {
		t.Fatal(err)
	}
	before, _ := svc.GetMemory(tasks[0].ID)
	if before.Kind != memory.KindTask {
		t.Fatalf("prepare mutated memory: kind=%s", before.Kind)
	}
	_, wrongTokenErr := svc.ConfirmOperation(plan.ID, "nope")
	if code := domainCode(t, wrongTokenErr); code != memory.CodeBadToken {
		t.Fatalf("wrong token code=%s want %s", code, memory.CodeBadToken)
	}
	applied, err := svc.ConfirmOperation(plan.ID, plan.Token)
	if err != nil {
		t.Fatal(err)
	}
	if applied.Status != memory.OpStatusApplied {
		t.Fatalf("plan status=%s", applied.Status)
	}
	after, _ := svc.GetMemory(tasks[0].ID)
	if after.Kind != memory.KindPreference || after.Temporary || after.PromotedBy != plan.ID {
		t.Fatalf("promotion effect wrong: %+v", after)
	}
}

func TestConflictDetectedAndAcceptResolution(t *testing.T) {
	svc, _, _ := newTestService(t)
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

	mustIngest(t, svc, factInput("s1", "e1", "首选编辑器是 Neovim", "editor", "neovim", at))
	res := mustIngest(t, svc, factInput("s2", "e2", "首选编辑器改成 VS Code", "editor", "vscode", at.Add(time.Hour)))
	if len(res.ConflictIDs) != 1 {
		t.Fatalf("conflict ids=%v want 1", res.ConflictIDs)
	}
	conflicts := svc.ListConflicts("open")
	if len(conflicts) != 1 || conflicts[0].CandidateID == "" {
		t.Fatalf("open conflicts=%+v", conflicts)
	}
	c := conflicts[0]
	candidate, _ := svc.GetMemory(c.CandidateID)
	if candidate.Status != memory.StatusConflicted {
		t.Fatalf("candidate status=%s want conflicted", candidate.Status)
	}

	plan, err := svc.PrepareOperation(memory.OperationRequest{
		Type: memory.OpResolveConflict, ConflictID: c.ID, Resolution: memory.ResolutionAcceptCandidate,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ConfirmOperation(plan.ID, plan.Token); err != nil {
		t.Fatal(err)
	}
	resolved := svc.ListConflicts("resolved")
	if len(resolved) != 1 || resolved[0].Resolution != memory.ResolutionAcceptCandidate {
		t.Fatalf("resolved conflicts=%+v", resolved)
	}
	winner, _ := svc.GetMemory(c.CandidateID)
	loser, _ := svc.GetMemory(c.CanonicalID)
	if winner.Status != memory.StatusActive || loser.Status != memory.StatusSuperseded || loser.SupersededBy != winner.ID {
		t.Fatalf("resolution effects wrong: winner=%s loser=%s by=%s", winner.Status, loser.Status, loser.SupersededBy)
	}

	// Resolving an already resolved conflict is rejected at prepare.
	_, err = svc.PrepareOperation(memory.OperationRequest{
		Type: memory.OpResolveConflict, ConflictID: c.ID, Resolution: memory.ResolutionKeepCurrent,
	})
	if code := domainCode(t, err); code != memory.CodeConflictNotOpen {
		t.Fatalf("re-resolve code=%s want %s", code, memory.CodeConflictNotOpen)
	}
}

func TestDeletedSessionCannotRecontribute(t *testing.T) {
	svc, _, dir := newTestService(t)
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	in := factInput("gone", "i1", "一条来自将被删除会话的事实", "topic", "v1", at)
	mustIngest(t, svc, in)
	before := svc.Stats().Memories

	if _, err := svc.DeleteSession("gone"); err != nil {
		t.Fatal(err)
	}
	_, err := svc.IngestSession(in)
	if code := domainCode(t, err); code != memory.CodeSessionDeleted {
		t.Fatalf("replay deleted session code=%s want session_deleted", code)
	}
	if got := svc.Stats().Memories; got != before {
		t.Fatalf("deleted session replay changed memory count %d -> %d", before, got)
	}
	failures := svc.ListFailures()
	if len(failures) != 1 || failures[0].Code != memory.CodeSessionDeleted || failures[0].SessionID != "gone" {
		t.Fatalf("failure ledger=%+v", failures)
	}

	// A fresh process reloading the directory sees the tombstone and failure.
	fresh, err := memory.New(memory.Config{DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	sessions := fresh.ListSessions()
	if len(sessions) != 1 || sessions[0].Status != memory.SessionDeleted {
		t.Fatalf("reloaded sessions=%+v", sessions)
	}
	if len(fresh.ListFailures()) != 1 {
		t.Fatal("failure records did not persist")
	}
}

func TestInvalidItemsAuditedButSessionAccepted(t *testing.T) {
	svc, _, _ := newTestService(t)
	at := time.Now()
	in := memory.SessionInput{SessionID: "bad", Source: "x", GeneratedAt: at, Items: []memory.SummaryItem{
		{ItemID: "ok", Kind: memory.KindFact, Text: "有效条目", EventAt: at},
		{ItemID: "empty", Kind: memory.KindFact, Text: "   ", EventAt: at},
		{ItemID: "badkind", Kind: memory.Kind("nope"), Text: "坏类型", EventAt: at},
	}}
	res := mustIngest(t, svc, in)
	if len(res.Created) != 1 || len(res.Rejected) != 2 {
		t.Fatalf("created=%d rejected=%d", len(res.Created), len(res.Rejected))
	}
	failures := svc.ListFailures()
	if len(failures) != 2 || failures[0].Detail["reason"] != "empty_text" || failures[1].Detail["reason"] != "unknown_kind" {
		t.Fatalf("failure details=%+v", failures)
	}
}
