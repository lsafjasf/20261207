package memory

import (
	"errors"
	"fmt"
	"time"
)

// ErrActiveLease is returned when cleanup finds a lease still held.
var ErrActiveLease = errors.New("task still holds an active resource lease")

// EndTask marks a task as ended: every draft of the task receives an
// expiry of now+countdown and the cleanup countdown starts. Temporary
// entries are never promoted to long-term storage here; once the user
// has left, drafts can only be extended explicitly or purged.
func (s *Store) EndTask(taskID string, countdown time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.tasks[taskID] = true
	for _, e := range s.entries {
		if e.TaskID == taskID && e.Kind == KindDraft {
			e.ExpiresAt = now.Add(countdown)
		}
	}
	s.scheduleLocked(taskID)
}

// Interrupt pauses the cleanup countdown of a task (user left /
// connection lost). The remaining time is preserved.
func (s *Store) Interrupt(taskID, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cd, ok := s.timers[taskID]
	if !ok || cd.paused {
		return
	}
	cd.remaining = time.Until(cd.deadline)
	if cd.remaining < 0 {
		cd.remaining = 0
	}
	cd.timer.Stop()
	cd.paused = true
	s.events = append(s.events, Event{Type: "interrupt", TaskID: taskID, At: s.now(), Detail: reason})
}

// Resume continues the countdown from the remaining validity period
// and shifts the expiry of the task's temporary entries by the paused
// duration, so the countdown picks up where it left off.
func (s *Store) Resume(taskID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cd, ok := s.timers[taskID]
	if !ok || !cd.paused {
		return
	}
	now := s.now()
	paused := now.Sub(cd.deadline.Add(-cd.remaining)) // now - pauseStart
	for _, e := range s.entries {
		if e.TaskID == taskID && e.Kind != KindPreference && !e.ExpiresAt.IsZero() {
			e.ExpiresAt = e.ExpiresAt.Add(paused)
		}
	}
	cd.deadline = now.Add(cd.remaining)
	cd.timer = time.AfterFunc(cd.remaining, func() { s.cleanupTick(taskID) })
	cd.paused = false
	s.events = append(s.events, Event{Type: "resume", TaskID: taskID, At: now})
}

// scheduleLocked (re)arms the cleanup timer of a task to fire at the
// nearest expiry among its temporary entries. Must hold s.mu.
func (s *Store) scheduleLocked(taskID string) {
	if cd, ok := s.timers[taskID]; ok && !cd.paused {
		cd.timer.Stop()
		delete(s.timers, taskID)
	} else if ok && cd.paused {
		return // interrupted: resume will re-arm
	}
	var next time.Time
	for _, e := range s.entries {
		if e.TaskID != taskID || e.Kind == KindPreference || e.ExpiresAt.IsZero() {
			continue
		}
		if next.IsZero() || e.ExpiresAt.Before(next) {
			next = e.ExpiresAt
		}
	}
	if next.IsZero() {
		return
	}
	delay := time.Until(next)
	if delay < 0 {
		delay = 0
	}
	s.timers[taskID] = &countdown{
		remaining: delay,
		deadline:  next,
		timer:     time.AfterFunc(delay, func() { s.cleanupTick(taskID) }),
	}
}

// cleanupTick runs when a countdown fires. Cleanup still enforces
// permission and lease verification; failures are recorded as events.
func (s *Store) cleanupTick(taskID string) {
	if _, err := s.Cleanup("system", taskID); err != nil {
		s.mu.Lock()
		s.events = append(s.events, Event{
			Type: "cleanup-blocked", TaskID: taskID, At: s.now(), Detail: err.Error(),
		})
		s.mu.Unlock()
	}
}

// Cleanup purges the expired temporary entries of a task after
// verifying the operator's permission and that no resource lease of
// the task is still active. The pass is archived as a CleanupRecord
// carrying the cleanup time. Preferences are never touched.
func (s *Store) Cleanup(operator, taskID string) (CleanupRecord, error) {
	if err := RequireRole(s.perms, operator, RoleOperator); err != nil {
		return CleanupRecord{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for _, l := range s.leases {
		if l.TaskID == taskID && l.Active(now) {
			return CleanupRecord{}, fmt.Errorf("%w: %s (%s)", ErrActiveLease, l.ID, l.Resource)
		}
	}
	rec := CleanupRecord{
		TaskID:         taskID,
		CleanedAt:      now,
		Operator:       operator,
		PermissionOK:   true,
		LeasesVerified: true,
	}
	for id, e := range s.entries {
		if e.TaskID == taskID && e.Kind != KindPreference && e.Expired(now) {
			rec.RemovedEntries = append(rec.RemovedEntries, id)
			delete(s.entries, id)
		}
	}
	if cd, ok := s.timers[taskID]; ok && !cd.paused {
		cd.timer.Stop()
		delete(s.timers, taskID)
	}
	if s.arch != nil {
		if err := s.arch.LogCleanup(rec); err != nil {
			return CleanupRecord{}, err
		}
	}
	// Re-arm if extended entries still await a later expiry.
	s.scheduleLocked(taskID)
	return rec, nil
}

// AddLease registers a resource lease for a task.
func (s *Store) AddLease(l Lease) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.leases[l.ID] = &l
}

// ReleaseLease marks a lease as released.
func (s *Store) ReleaseLease(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if l, ok := s.leases[id]; ok {
		l.ReleasedAt = s.now()
	}
}

// Leases returns the leases of a task.
func (s *Store) Leases(taskID string) []Lease {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Lease
	for _, l := range s.leases {
		if l.TaskID == taskID {
			out = append(out, *l)
		}
	}
	return out
}
