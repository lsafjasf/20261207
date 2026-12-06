package memoryexport

import "encoding/json"

func (s *Store) CreateJob(job *ImportJob) *ImportJob {
	s.mu.Lock()
	defer s.mu.Unlock()
	clone := cloneJob(job)
	s.jobs[job.ID] = clone
	return cloneJob(clone)
}

func (s *Store) UpdateJob(job *ImportJob) *ImportJob {
	s.mu.Lock()
	defer s.mu.Unlock()
	clone := cloneJob(job)
	s.jobs[job.ID] = clone
	return cloneJob(clone)
}

func (s *Store) GetJob(id string) (*ImportJob, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	job, ok := s.jobs[id]
	if !ok {
		return nil, false
	}
	return cloneJob(job), true
}

func (s *Store) AddConflict(conflict *Conflict) *Conflict {
	s.mu.Lock()
	defer s.mu.Unlock()
	clone := cloneConflict(conflict)
	s.conflicts[conflict.ID] = clone
	return cloneConflict(clone)
}

func (s *Store) UpdateConflict(conflict *Conflict) *Conflict {
	s.mu.Lock()
	defer s.mu.Unlock()
	clone := cloneConflict(conflict)
	s.conflicts[conflict.ID] = clone
	return cloneConflict(clone)
}

func (s *Store) GetConflict(id string) (*Conflict, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	conflict, ok := s.conflicts[id]
	if !ok {
		return nil, false
	}
	return cloneConflict(conflict), true
}

func (s *Store) ListConflicts(importID string) []*Conflict {
	s.mu.RLock()
	defer s.mu.RUnlock()
	conflicts := make([]*Conflict, 0)
	for _, conflict := range s.conflicts {
		if importID == "" || conflict.ImportID == importID {
			conflicts = append(conflicts, cloneConflict(conflict))
		}
	}
	return conflicts
}

func cloneJob(job *ImportJob) *ImportJob {
	if job == nil {
		return nil
	}
	clone := *job
	clone.Resources = cloneResourceSlice(job.Resources)
	clone.MemoryScopes = cloneScopeSlice(job.MemoryScopes)
	if job.Failures != nil {
		clone.Failures = append([]ImportFailure{}, job.Failures...)
	}
	if job.ConflictIDs != nil {
		clone.ConflictIDs = append([]string{}, job.ConflictIDs...)
	}
	if job.CompletedAt != nil {
		completed := *job.CompletedAt
		clone.CompletedAt = &completed
	}
	return &clone
}

func cloneConflict(conflict *Conflict) *Conflict {
	if conflict == nil {
		return nil
	}
	clone := *conflict
	clone.Current.Payload = append(json.RawMessage(nil), conflict.Current.Payload...)
	clone.Incoming.Payload = append(json.RawMessage(nil), conflict.Incoming.Payload...)
	if conflict.ResolvedAt != nil {
		resolved := *conflict.ResolvedAt
		clone.ResolvedAt = &resolved
	}
	return &clone
}
