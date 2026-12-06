package memory

import "time"

// compactLocked folds the working entries into a checkpoint. Facts are carried
// forward with their citation sources; ephemeral content never reaches here.
func (s *Store) compactLocked(task *TaskState, at time.Time) {
	seq := 1
	if task.Checkpoint != nil {
		seq = task.Checkpoint.Sequence + 1
	}

	keep := s.policy.MaxEntries
	if keep < 0 {
		keep = 0
	}
	var retained []Entry
	if keep > 0 && len(task.Entries) > keep {
		retained = append([]Entry(nil), task.Entries[len(task.Entries)-keep:]...)
	} else {
		retained = append([]Entry(nil), task.Entries...)
	}

	sources := make([]SourceRef, 0, len(task.Entries))
	seen := map[string]bool{}
	for _, e := range task.Entries {
		if seen[e.MsgID] {
			continue
		}
		seen[e.MsgID] = true
		sources = append(sources, SourceRef{MsgID: e.MsgID, Source: e.Source, Run: e.Run})
	}

	task.Checkpoint = &Checkpoint{
		Sequence:  seq,
		Summary:   summarize(seq, retained, len(task.Entries)),
		CreatedAt: at,
		Sources:   sources,
	}
	task.Entries = retained
	task.UpdatedAt = at
}

func summarize(seq int, retained []Entry, total int) string {
	if len(retained) == 0 {
		return "checkpoint seq=" + itoa(seq) + "; facts=" + itoa(total) + "; no retained facts"
	}
	head := retained[len(retained)-1].Content
	if len(head) > 64 {
		head = head[:64] + "…"
	}
	return "checkpoint seq=" + itoa(seq) +
		"; facts=" + itoa(total) + "; latest=" + head
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// Complete marks a task finished. No further writes are accepted; the task
// stays readable until the retention sweep tombstones it.
func (s *Store) Complete(taskID string, at time.Time) (*TaskState, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	task, ok := s.tasks[taskID]
	if !ok {
		return nil, false
	}
	task.Status = StatusComplete
	task.CompletedAt = at
	task.UpdatedAt = at
	task.History = append(task.History, HistoryEvent{
		TaskID: taskID, Run: task.Run, Status: StatusTaskCompleted,
		At: at, Snapshot: task.SummaryLine(),
	})
	return cloneTask(task), true
}

// Sweep archives completed tasks whose retention window elapsed. Archived
// states are returned so the caller can deliver them to a JSON file, and the
// tasks become tombstones that reject late subtasks.
func (s *Store) Sweep(at time.Time) []*TaskState {
	s.mu.Lock()
	defer s.mu.Unlock()
	var archived []*TaskState
	for id, task := range s.tasks {
		if task.Status != StatusComplete || task.CompletedAt.IsZero() {
			continue
		}
		if at.Sub(task.CompletedAt) < s.policy.RetainCompleted {
			continue
		}
		archived = append(archived, cloneTask(task))
		s.tombstones[id] = Tombstone{
			CompletedAt: task.CompletedAt, SweptAt: at, Run: task.Run,
		}
		delete(s.tasks, id)
	}
	return archived
}

// View returns a copied task state.
func (s *Store) View(taskID string) (*TaskState, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	task, ok := s.tasks[taskID]
	if !ok {
		return nil, false
	}
	return cloneTask(task), true
}

// Tombstone reports whether a task was completed and swept.
func (s *Store) Tombstone(taskID string) (Tombstone, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok := s.tombstones[taskID]
	return t, ok
}

// Citations exposes the reference sources carried by the latest checkpoint.
func (s *Store) Citations(taskID string) ([]SourceRef, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	task, ok := s.tasks[taskID]
	if !ok || task.Checkpoint == nil {
		return nil, ok
	}
	return append([]SourceRef(nil), task.Checkpoint.Sources...), true
}

// TaskIDs lists live task identifiers.
func (s *Store) TaskIDs() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := make([]string, 0, len(s.tasks))
	for id := range s.tasks {
		ids = append(ids, id)
	}
	return ids
}
