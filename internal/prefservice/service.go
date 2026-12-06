package prefservice

import (
	"sync"
	"time"

	"prefservice/internal/region"
	"prefservice/internal/taskflow"
)

// Service wires the preference manager, task registry and local
// regional expression mock together.
type Service struct {
	Manager *Manager
	Tasks   *TaskRegistry
	Regions *region.Mock
	Now     func() time.Time
}

// NewService assembles the service from its storage paths.
func NewService(archivePath, regionMockPath string) (*Service, error) {
	archive := NewArchive(archivePath)
	manager, err := NewManager(archive)
	if err != nil {
		return nil, err
	}
	mock, err := region.LoadMock(regionMockPath)
	if err != nil {
		return nil, err
	}
	now := time.Now
	manager.SetClock(now)
	return &Service{
		Manager: manager,
		Tasks:   NewTaskRegistry(now),
		Regions: mock,
		Now:     now,
	}, nil
}

// TaskRegistry keeps state-driven tasks keyed by ID.
type TaskRegistry struct {
	mu    sync.Mutex
	tasks map[string]*taskflow.Task
	now   func() time.Time
}

// NewTaskRegistry builds an empty registry.
func NewTaskRegistry(now func() time.Time) *TaskRegistry {
	return &TaskRegistry{tasks: map[string]*taskflow.Task{}, now: now}
}

// Create registers a new pending task carrying the current run/version.
func (r *TaskRegistry) Create(id string, run, version int64) taskflow.Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	task := taskflow.New(id, run, version, r.now())
	r.tasks[id] = task
	return task.Snapshot()
}

// Get returns the task view and whether it exists.
func (r *TaskRegistry) Get(id string) (taskflow.Snapshot, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	task, ok := r.tasks[id]
	if !ok {
		return taskflow.Snapshot{}, false
	}
	return task.Snapshot(), true
}

// Advance applies a state transition to one task.
func (r *TaskRegistry) Advance(id string, next taskflow.State) (taskflow.Snapshot, error) {
	r.mu.Lock()
	task, ok := r.tasks[id]
	r.mu.Unlock()
	if !ok {
		return taskflow.Snapshot{}, ErrUnknownTask
	}
	return task.Advance(next, r.now())
}

// Lock marks a task as locked.
func (r *TaskRegistry) Lock(id string) (taskflow.Snapshot, error) {
	r.mu.Lock()
	task, ok := r.tasks[id]
	r.mu.Unlock()
	if !ok {
		return taskflow.Snapshot{}, ErrUnknownTask
	}
	return task.Lock(), nil
}

// Unlock releases a task lock.
func (r *TaskRegistry) Unlock(id string) (taskflow.Snapshot, error) {
	r.mu.Lock()
	task, ok := r.tasks[id]
	r.mu.Unlock()
	if !ok {
		return taskflow.Snapshot{}, ErrUnknownTask
	}
	return task.Unlock(), nil
}

// List returns snapshots of every registered task.
func (r *TaskRegistry) List() []taskflow.Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]taskflow.Snapshot, 0, len(r.tasks))
	for _, task := range r.tasks {
		out = append(out, task.Snapshot())
	}
	return out
}
