package main

import (
	"fmt"
	"path/filepath"
	"time"

	"taskmemory/internal/memory"
	"taskmemory/internal/mock"
	"taskmemory/internal/server"
)

type controllableClock struct{ t time.Time }

func (c *controllableClock) now() time.Time          { return c.t }
func (c *controllableClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newConfig(dir string, clock *controllableClock, retain time.Duration) server.Config {
	return server.Config{
		CheckpointPath: filepath.Join(dir, "checkpoint.json"),
		RecoveryPath:   filepath.Join(dir, "recovery.json"),
		ArchivePath:    filepath.Join(dir, "archive.json"),
		Policy: memory.RetentionPolicy{
			RetainCompleted:     retain,
			CompactionThreshold: 5,
			MaxEntries:          3,
		},
		Now: clock.now,
	}
}

func section(title string) {
	fmt.Printf("\n=== %s ===\n", title)
}

func memoryPolicy() memory.RetentionPolicy {
	return memory.RetentionPolicy{
		RetainCompleted:     time.Minute,
		CompactionThreshold: 5,
		MaxEntries:          3,
	}
}

func runDemo(dir string) error {
	clock := &controllableClock{t: time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)}
	cfg := newConfig(dir, clock, 2*time.Minute)

	section("process 1: ingest mock messages (facts compacted, noise dropped)")
	svc := server.New(cfg, mock.New(mock.DefaultScript()))
	for {
		msg, res, err := svc.IngestMock()
		if err == mock.ErrExhausted {
			break
		}
		if err != nil {
			return err
		}
		fmt.Printf("ingest %s task=%s kind=%s -> %s %s compact=%v\n",
			msg.MsgID, msg.TaskID, msg.Kind, res.Status, res.Detail, res.CompactionRan)
	}

	task, citations, ok := svc.Task("task-A")
	if !ok {
		return fmt.Errorf("task-A missing after ingest")
	}
	printTaskState(task, citations)

	section("process 1: complete task-A, then a late subtask write is rejected")
	if _, err := svc.Complete("task-A"); err != nil {
		return err
	}
	late := memory.Message{
		MsgID: "late-1", TaskID: "task-A", SubID: "sub-late", Run: 1,
		Kind: memory.KindFact, Source: "mock://sub-late", Content: "write after completion",
	}
	res, err := svc.Submit(late)
	if err != nil {
		return err
	}
	fmt.Printf("late write while complete -> %s: %s\n", res.Status, res.Detail)

	section("process 1: exits; durable checkpoint written to " + cfg.CheckpointPath)

	section("process 2: restart, validate checksum, deliver recovered data to JSON")
	svc2 := server.New(cfg, mock.New(mock.DefaultScript()))
	if err := svc2.Recover(); err != nil {
		return err
	}
	fmt.Println("recovery validated and delivered to", cfg.RecoveryPath)
	task2, citations2, ok := svc2.Task("task-A")
	if !ok {
		return fmt.Errorf("task-A missing after recovery")
	}
	printTaskState(task2, citations2)

	section("process 2: mock rewinds to run 2 and replays duplicates")
	run := svc2.RewindMock()
	for {
		msg, r2, err := svc2.IngestMock()
		if err == mock.ErrExhausted {
			break
		}
		if err != nil {
			return err
		}
		fmt.Printf("replay run=%d %s task=%s -> %s\n", run, msg.MsgID, msg.TaskID, r2.Status)
	}

	section("process 2: retention window passes; sweep archives task-A and tombstones it")
	clock.advance(3 * time.Minute)
	archived, err := svc2.Sweep()
	if err != nil {
		return err
	}
	for _, a := range archived {
		fmt.Printf("archived %s status=%s run=%d history_events=%d\n",
			a.TaskID, a.Status, a.Run, len(a.History))
	}

	section("process 2: late subtask cannot rewrite swept task-A")
	res, err = svc2.Submit(late)
	if err != nil {
		return err
	}
	fmt.Printf("late write after sweep -> %s: %s\n", res.Status, res.Detail)

	section("artifacts")
	fmt.Println("checkpoint:", cfg.CheckpointPath)
	fmt.Println("recovery  :", cfg.RecoveryPath)
	fmt.Println("archive   :", cfg.ArchivePath)
	return nil
}

func printTaskState(task *memory.TaskState, citations []memory.SourceRef) {
	fmt.Printf("task=%s status=%s run=%d entries=%d\n",
		task.TaskID, task.Status, task.Run, len(task.Entries))
	if task.Checkpoint != nil {
		fmt.Printf("  checkpoint seq=%d sources=%d summary=%q\n",
			task.Checkpoint.Sequence, len(task.Checkpoint.Sources), task.Checkpoint.Summary)
	}
	fmt.Printf("  history events=%d\n", len(task.History))
	fmt.Printf("  citations (%d):\n", len(citations))
	for _, c := range citations {
		fmt.Printf("    - msg=%s source=%s run=%d\n", c.MsgID, c.Source, c.Run)
	}
}
