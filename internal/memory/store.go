package memory

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// ErrUnknownTask is returned when a task neither exists nor is tombstoned.
var ErrUnknownTask = errors.New("unknown task")

// Store is the concurrency-safe task-local memory.
type Store struct {
	mu         sync.RWMutex
	tasks      map[string]*TaskState
	tombstones map[string]Tombstone
	policy     RetentionPolicy
	now        func() time.Time
}

// New builds an empty store.
func New(policy RetentionPolicy, now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}
	if policy.CompactionThreshold <= 0 {
		policy = DefaultPolicy()
	}
	return &Store{
		tasks:      map[string]*TaskState{},
		tombstones: map[string]Tombstone{},
		policy:     policy,
		now:        now,
	}
}

// FromSnapshot rebuilds a store from recovered state.
func FromSnapshot(s *Snapshot, policy RetentionPolicy, now func() time.Time) *Store {
	st := New(policy, now)
	if s == nil {
		return st
	}
	if s.Tasks != nil {
		st.tasks = s.Tasks
	}
	if s.Tombstones != nil {
		st.tombstones = s.Tombstones
	}
	return st
}

// Snapshot returns a deep-enough copy for durable persistence.
func (s *Store) Snapshot() *Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tasks := make(map[string]*TaskState, len(s.tasks))
	for id, t := range s.tasks {
		cp := cloneTask(t)
		tasks[id] = cp
	}
	stones := make(map[string]Tombstone, len(s.tombstones))
	for id, t := range s.tombstones {
		stones[id] = t
	}
	return &Snapshot{
		SchemaVersion: SchemaVersion,
		GeneratedAt:   s.now(),
		Tasks:         tasks,
		Tombstones:    stones,
	}
}

// Submit applies one inbound message. It is idempotent per MsgID and
// rejects late messages that arrive after a task has completed.
func (s *Store) Submit(m Message) Result {
	if m.MsgID == "" || m.TaskID == "" {
		return Result{Status: StatusLateRejected, Detail: "msg_id and task_id are required"}
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	if _, dead := s.tombstones[m.TaskID]; dead {
		return s.recordReject(nil, m, now, StatusLateRejected,
			"task completed and swept; late subtask cannot recreate memory")
	}

	task, ok := s.tasks[m.TaskID]
	if !ok {
		task = &TaskState{TaskID: m.TaskID, Status: StatusRunning, Run: m.Run}
		s.tasks[m.TaskID] = task
	}

	// The observed producer run number always wins so restarts/duplicate
	// deliveries keep the run number visible on state and history.
	if m.Run > task.Run {
		task.Run = m.Run
	}

	if ev, dup := findHistory(task.History, m.MsgID); dup {
		task.History = append(task.History, HistoryEvent{
			MsgID: m.MsgID, TaskID: m.TaskID, SubID: m.SubID, Run: m.Run,
			Status: StatusDuplicate, Source: m.Source, At: now,
			Detail: "duplicate delivery of " + ev.MsgID + " first seen at " + ev.At.Format(time.RFC3339),
		})
		task.UpdatedAt = now
		return Result{
			Status: StatusDuplicate,
			Detail: "msg_id already processed at " + ev.At.Format(time.RFC3339),
			Task:   cloneTask(task),
		}
	}

	if task.Status == StatusComplete {
		return s.recordReject(task, m, now, StatusLateRejected,
			"task already complete; late subtask write rejected")
	}

	if m.Kind == KindNoise {
		task.History = append(task.History, HistoryEvent{
			MsgID: m.MsgID, TaskID: m.TaskID, SubID: m.SubID, Run: m.Run,
			Status: StatusEphemeral, Source: m.Source, At: now,
			Detail: "ephemeral content not retained",
		})
		task.UpdatedAt = now
		return Result{Status: StatusEphemeral, Detail: "irrelevant content dropped", Task: cloneTask(task)}
	}

	task.Entries = append(task.Entries, Entry{
		MsgID: m.MsgID, SubID: m.SubID, Run: m.Run, Content: m.Content,
		Source: m.Source, AddedAt: now,
	})
	task.History = append(task.History, HistoryEvent{
		MsgID: m.MsgID, TaskID: m.TaskID, SubID: m.SubID, Run: m.Run,
		Status: StatusAccepted, Source: m.Source, At: now,
	})
	task.UpdatedAt = now

	ran := false
	if len(task.Entries) >= s.policy.CompactionThreshold {
		s.compactLocked(task, now)
		ran = true
	}
	return Result{Status: StatusAccepted, Task: cloneTask(task), CompactionRan: ran}
}

func (s *Store) recordReject(task *TaskState, m Message, at time.Time, status, detail string) Result {
	ev := HistoryEvent{
		MsgID: m.MsgID, TaskID: m.TaskID, SubID: m.SubID, Run: m.Run,
		Status: status, Source: m.Source, At: at, Detail: detail,
	}
	if task != nil {
		ev.Snapshot = task.SummaryLine()
		task.History = append(task.History, ev)
		task.UpdatedAt = at
		return Result{Status: status, Detail: detail, Task: cloneTask(task)}
	}
	// Tombstoned task: keep the rejection visible without recreating state.
	ev.Snapshot = "tombstoned"
	s.tombstones[m.TaskID] = mergeStone(s.tombstones[m.TaskID], at)
	return Result{Status: status, Detail: detail}
}

func findHistory(events []HistoryEvent, msgID string) (HistoryEvent, bool) {
	for _, ev := range events {
		if ev.MsgID == msgID {
			return ev, true
		}
	}
	return HistoryEvent{}, false
}

func mergeStone(t Tombstone, at time.Time) Tombstone {
	if t.SweptAt.IsZero() {
		t.SweptAt = at
	}
	return t
}

func cloneTask(t *TaskState) *TaskState {
	if t == nil {
		return nil
	}
	cp := *t
	cp.Entries = append([]Entry(nil), t.Entries...)
	cp.History = append([]HistoryEvent(nil), t.History...)
	if t.Checkpoint != nil {
		cp.Checkpoint = &Checkpoint{}
		*cp.Checkpoint = *t.Checkpoint
		cp.Checkpoint.Sources = append([]SourceRef(nil), t.Checkpoint.Sources...)
	}
	return &cp
}

// SummaryLine renders a compact one-line state snapshot for history records.
func (t *TaskState) SummaryLine() string {
	ck := 0
	if t.Checkpoint != nil {
		ck = t.Checkpoint.Sequence
	}
	return fmt.Sprintf("task=%s status=%s run=%d entries=%d checkpoint=%d history=%d",
		t.TaskID, t.Status, t.Run, len(t.Entries), ck, len(t.History))
}
