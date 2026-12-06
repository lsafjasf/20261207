package mock

import (
	"testing"

	"taskmemory/internal/memory"
)

func TestRewindReplaysWithAdvancingRun(t *testing.T) {
	src := New([]memory.Message{
		{MsgID: "m1", TaskID: "t1", Kind: memory.KindFact},
		{MsgID: "m2", TaskID: "t1", Kind: memory.KindFact},
	})

	first, err := src.Next()
	if err != nil || first.Run != 1 {
		t.Fatalf("first run = %d, err=%v", first.Run, err)
	}
	if _, err := src.Next(); err != nil {
		t.Fatal(err)
	}
	if _, err := src.Next(); err != ErrExhausted {
		t.Fatalf("exhaustion err = %v, want ErrExhausted", err)
	}

	run := src.Rewind()
	if run != 2 || src.Run() != 2 || src.Remaining() != 2 {
		t.Fatalf("rewind state wrong: run=%d remaining=%d", run, src.Remaining())
	}
	replayed, err := src.Next()
	if err != nil {
		t.Fatal(err)
	}
	if replayed.Run != 2 || replayed.MsgID != "m1" {
		t.Fatalf("replayed msg = %+v, want m1 at run 2", replayed)
	}
}
