package service

import (
	"fmt"
	"time"

	"memoryd/internal/model"
)

func (s *Service) appendHistory(st *model.State, snapshot model.HistorySnapshot) *model.HistorySnapshot {
	if len(st.History) > 0 {
		snapshot.PreviousID = st.History[len(st.History)-1].ID
	}
	if snapshot.ID == "" {
		snapshot.ID = fmt.Sprintf("history-%06d", snapshot.Version)
	}
	if snapshot.CreatedAt.IsZero() {
		snapshot.CreatedAt = s.clock()
	}
	snapshot.MemoryStatuses = map[string]string{}
	snapshot.ReferenceStatuses = map[string]string{}
	snapshot.TaskStatuses = map[string]string{}
	for id, memory := range st.Memories {
		snapshot.MemoryStatuses[id] = memory.Status
	}
	for id, ref := range st.References {
		snapshot.ReferenceStatuses[id] = ref.Status
	}
	for id, task := range st.Tasks {
		snapshot.TaskStatuses[id] = task.Status
	}
	st.History = append(st.History, &snapshot)
	return &snapshot
}

func (s *Service) appendIdempotentHistory(st *model.State, snapshot model.HistorySnapshot, now time.Time) *model.HistorySnapshot {
	if snapshot.CreatedAt.IsZero() {
		snapshot.CreatedAt = now
	}
	return s.appendHistory(st, snapshot)
}
