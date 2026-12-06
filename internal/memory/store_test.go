package memory

import (
	"testing"
	"time"
)

func testClock() (*time.Time, func() time.Time) {
	base := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	return &base, func() time.Time { return base }
}

func TestSubmitCompactsFactsAndDropsNoise(t *testing.T) {
	_, now := testClock()
	store := New(RetentionPolicy{CompactionThreshold: 3, MaxEntries: 2, RetainCompleted: time.Minute}, now)

	noise := Message{MsgID: "n1", TaskID: "t1", Kind: KindNoise, Source: "src-n", Content: "ping"}
	if r := store.Submit(noise); r.Status != StatusEphemeral {
		t.Fatalf("noise status = %s, want ephemeral", r.Status)
	}

	for i, id := range []string{"f1", "f2", "f3"} {
		r := store.Submit(Message{MsgID: id, TaskID: "t1", Kind: KindFact, Source: "src-" + id, Content: "fact " + id})
		if r.Status != StatusAccepted {
			t.Fatalf("fact %d status = %s", i, r.Status)
		}
	}

	task, ok := store.View("t1")
	if !ok {
		t.Fatal("task t1 missing")
	}
	if task.Checkpoint == nil {
		t.Fatal("expected compaction checkpoint")
	}
	if task.Checkpoint.Sequence != 1 {
		t.Fatalf("checkpoint seq = %d, want 1", task.Checkpoint.Sequence)
	}
	if len(task.Entries) != 2 {
		t.Fatalf("retained entries = %d, want 2", len(task.Entries))
	}
	// Noise never enters the checkpoint citations.
	for _, c := range task.Checkpoint.Sources {
		if c.MsgID == "n1" {
			t.Fatal("ephemeral message leaked into checkpoint citations")
		}
	}
	if len(task.Checkpoint.Sources) != 3 {
		t.Fatalf("citations = %d, want 3", len(task.Checkpoint.Sources))
	}
	// The ephemeral event is still in the audit history.
	if _, ok := findHistory(task.History, "n1"); !ok {
		t.Fatal("ephemeral message missing from history")
	}
}

func TestDuplicateIsIdempotent(t *testing.T) {
	_, now := testClock()
	store := New(DefaultPolicy(), now)
	msg := Message{MsgID: "d1", TaskID: "t1", Run: 1, Kind: KindFact, Source: "src", Content: "x"}

	first := store.Submit(msg)
	second := store.Submit(msg)
	if first.Status != StatusAccepted || second.Status != StatusDuplicate {
		t.Fatalf("statuses = %s, %s", first.Status, second.Status)
	}
	task, _ := store.View("t1")
	if len(task.Entries) != 1 || len(task.History) != 2 {
		t.Fatalf("entries=%d history=%d, want 1,2", len(task.Entries), len(task.History))
	}
}

func TestReplayAdvancesRunNumber(t *testing.T) {
	_, now := testClock()
	store := New(DefaultPolicy(), now)
	store.Submit(Message{MsgID: "r1", TaskID: "t1", Run: 1, Kind: KindFact, Source: "s"})
	store.Submit(Message{MsgID: "r2", TaskID: "t1", Run: 2, Kind: KindFact, Source: "s"})
	task, _ := store.View("t1")
	if task.Run != 2 {
		t.Fatalf("run = %d, want 2", task.Run)
	}
}

func TestLateWriteRejectedAfterComplete(t *testing.T) {
	_, now := testClock()
	store := New(DefaultPolicy(), now)
	store.Submit(Message{MsgID: "a1", TaskID: "t1", Kind: KindFact, Source: "s"})
	if _, ok := store.Complete("t1", now()); !ok {
		t.Fatal("complete failed")
	}
	r := store.Submit(Message{MsgID: "late", TaskID: "t1", Kind: KindFact, Source: "s"})
	if r.Status != StatusLateRejected {
		t.Fatalf("late status = %s, want late_rejected", r.Status)
	}
	task, _ := store.View("t1")
	if len(task.Entries) != 1 {
		t.Fatal("late write mutated completed task memory")
	}
}

func TestSweepTombstonesAndRejectsRecreation(t *testing.T) {
	base, now := testClock()
	store := New(RetentionPolicy{CompactionThreshold: 10, MaxEntries: 5, RetainCompleted: time.Minute}, now)
	store.Submit(Message{MsgID: "a1", TaskID: "t1", Kind: KindFact, Source: "s"})
	store.Complete("t1", *base)

	if archived := store.Sweep(*base); len(archived) != 0 {
		t.Fatalf("archived before retention = %d, want 0", len(archived))
	}
	*base = base.Add(2 * time.Minute)
	archived := store.Sweep(*base)
	if len(archived) != 1 {
		t.Fatalf("archived = %d, want 1", len(archived))
	}
	if _, ok := store.View("t1"); ok {
		t.Fatal("swept task still present in memory")
	}
	if _, ok := store.Tombstone("t1"); !ok {
		t.Fatal("tombstone missing after sweep")
	}
	r := store.Submit(Message{MsgID: "z1", TaskID: "t1", Kind: KindFact, Source: "s"})
	if r.Status != StatusLateRejected {
		t.Fatalf("post-sweep write = %s, want late_rejected", r.Status)
	}
	if _, ok := store.View("t1"); ok {
		t.Fatal("late subtask recreated swept task")
	}
}

func TestSnapshotRoundTripPreservesState(t *testing.T) {
	_, now := testClock()
	store := New(DefaultPolicy(), now)
	store.Submit(Message{MsgID: "a1", TaskID: "t1", Run: 1, Kind: KindFact, Source: "s", Content: "c"})
	snap := store.Snapshot()

	rebuilt := FromSnapshot(snap, DefaultPolicy(), now)
	task, ok := rebuilt.View("t1")
	if !ok {
		t.Fatal("task lost across snapshot round trip")
	}
	if task.Run != 1 || len(task.Entries) != 1 {
		t.Fatalf("rebuilt state wrong: run=%d entries=%d", task.Run, len(task.Entries))
	}
}
