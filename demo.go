package main

import (
	"fmt"
	"log"
	"time"

	"tempctx/memory"
)

// runDemo simulates the full lifecycle locally: task end with a
// cleanup countdown, a mock interrupt (user leaves) and resume, a
// mock renewal (extension request), permission and lease checks, and
// the final timed cleanup of temporary memory.
func runDemo(s *memory.Store, arch *memory.Archiver) {
	task := "task-1"
	step := func(format string, args ...any) {
		fmt.Printf("[%s] %s\n", time.Now().Format("15:04:05.000"), fmt.Sprintf(format, args...))
	}

	must := func(err error) {
		if err != nil {
			log.Fatal(err)
		}
	}

	step("写入任务草稿 d1/d2、带运行证据的执行 e1（保留 2s）、长期偏好 p1")
	must(s.Put(memory.Entry{ID: "d1", TaskID: task, Kind: memory.KindDraft, Content: "草稿：未完成的查询"}))
	must(s.Put(memory.Entry{ID: "d2", TaskID: task, Kind: memory.KindDraft, Content: "草稿：临时变量"}))
	must(s.Put(memory.Entry{ID: "e1", TaskID: task, Kind: memory.KindExecution,
		Content: "执行：报表生成", Evidence: "run-log://runs/42", Retention: 2 * time.Second}))
	must(s.Put(memory.Entry{ID: "p1", TaskID: task, Kind: memory.KindPreference, Content: "偏好：深色主题"}))

	s.AddLease(memory.Lease{ID: "L1", TaskID: task, Resource: "gpu-0",
		ExpiresAt: time.Now().Add(30 * time.Second)})
	step("任务持有资源租约 L1 (gpu-0)")

	s.EndTask(task, 2*time.Second)
	step("任务结束，临时上下文进入 2s 清理倒计时")

	time.Sleep(1 * time.Second)
	s.Interrupt(task, "mock: 用户离开/连接中断")
	step("mock 中断事件：倒计时暂停，保留剩余有效期")

	time.Sleep(1 * time.Second)
	s.Resume(task)
	step("恢复任务：从剩余有效期继续倒计时")

	if rec, err := s.Extend("ops", "d1", 5*time.Second); err == nil {
		step("mock 续期事件：d1 延长 5s，新到期 %s", rec.NewExpiry.Format("15:04:05.000"))
	}

	if _, err := s.Cleanup("alice", task); err != nil {
		step("权限核对：alice 执行清理被拒 -> %v", err)
	}
	if _, err := s.Cleanup("ops", task); err != nil {
		step("租约核对：L1 仍有效，清理被阻止 -> %v", err)
	}

	s.ReleaseLease("L1")
	step("租约 L1 已释放，等待倒计时到期自动清理…")

	waitFor(func() bool { _, ok := s.Get("d2"); return !ok }, 4*time.Second)
	if e, ok := s.Get("d1"); ok {
		step("首次清理完成：d2/e1 已清除；d1 因续期保留至 %s；p1 长期保留",
			e.ExpiresAt.Format("15:04:05.000"))
	}

	waitFor(func() bool { _, ok := s.Get("d1"); return !ok }, 7*time.Second)
	step("续期到期，d1 已清除；剩余条目：")
	for _, e := range s.List(task) {
		step("  保留 %s (%s): %s", e.ID, e.Kind, e.Content)
	}

	must(arch.Flush())
	step("延长申请与清理记录已按批次写入 data/ 下的 JSON 文件")
	for _, ev := range s.Events() {
		step("事件: %s task=%s %s", ev.Type, ev.TaskID, ev.Detail)
	}
}

func waitFor(cond func() bool, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}
