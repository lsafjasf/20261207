// Package taskflow provides a state-driven task interface with
// explicit transitions and advisory locking.
package taskflow

import (
	"errors"
	"sync"
	"time"
)

// State is one processing state of a task.
type State string

const (
	StatePending   State = "pending"
	StateRunning   State = "running"
	StateSucceeded State = "succeeded"
	StateFailed    State = "failed"
	StateCanceled  State = "canceled"
)

// transitions lists every legal advance between states.
var transitions = map[State][]State{
	StatePending:   {StateRunning, StateCanceled, StateFailed},
	StateRunning:   {StateSucceeded, StateFailed, StateCanceled},
	StateSucceeded: {},
	StateFailed:    {StatePending, StateRunning},
	StateCanceled:  {StatePending},
}

var (
	// ErrIllegalTransition is returned when a transition is not allowed.
	ErrIllegalTransition = errors.New("illegal task state transition")
	// ErrLocked is returned when a locked task receives a mutating call.
	ErrLocked = errors.New("task is locked")
)

// Task is the state-driven processing unit.
type Task struct {
	mu        sync.Mutex
	id        string
	state     State
	locked    bool
	run       int64
	version   int64
	createdAt time.Time
	updatedAt time.Time
	history   []Transition
}

// Transition records one state advance for auditability.
type Transition struct {
	From    State     `json:"from"`
	To      State     `json:"to"`
	Run     int64     `json:"run"`
	Version int64     `json:"version"`
	At      time.Time `json:"at"`
}

// Snapshot is the immutable view returned by read operations.
type Snapshot struct {
	ID        string       `json:"id"`
	State     State        `json:"state"`
	Locked    bool         `json:"locked"`
	Run       int64        `json:"run"`
	Version   int64        `json:"version"`
	CreatedAt time.Time    `json:"createdAt"`
	UpdatedAt time.Time    `json:"updatedAt"`
	History   []Transition `json:"history"`
}

// New creates a task in pending state at the given run/version.
func New(id string, run, version int64, now time.Time) *Task {
	return &Task{
		id:        id,
		state:     StatePending,
		run:       run,
		version:   version,
		createdAt: now,
		updatedAt: now,
	}
}

func (t *Task) snapshotLocked() Snapshot {
	history := append([]Transition(nil), t.history...)
	return Snapshot{
		ID:        t.id,
		State:     t.state,
		Locked:    t.locked,
		Run:       t.run,
		Version:   t.version,
		CreatedAt: t.createdAt,
		UpdatedAt: t.updatedAt,
		History:   history,
	}
}

// Snapshot returns the current task view.
func (t *Task) Snapshot() Snapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.snapshotLocked()
}

// Advance moves the task to next. Locked tasks and illegal
// transitions are rejected.
func (t *Task) Advance(next State, now time.Time) (Snapshot, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.locked {
		return t.snapshotLocked(), ErrLocked
	}
	for _, allowed := range transitions[t.state] {
		if allowed == next {
			previous := t.state
			t.state = next
			t.version++
			t.updatedAt = now
			t.history = append(t.history, Transition{
				From: previous, To: next, Run: t.run, Version: t.version, At: now,
			})
			return t.snapshotLocked(), nil
		}
	}
	return t.snapshotLocked(), ErrIllegalTransition
}

// Lock prevents further transitions until Unlock.
func (t *Task) Lock() Snapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.locked = true
	return t.snapshotLocked()
}

// Unlock releases the lock.
func (t *Task) Unlock() Snapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.locked = false
	return t.snapshotLocked()
}
