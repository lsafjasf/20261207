// Package task manages VQA tasks: staged processing, answers bound to
// region/object-version/time, human rejection, and regeneration after
// region invalidation while preserving status, processing state and
// caller.
package task

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"vqasvc/internal/archive"
	"vqasvc/internal/region"
	"vqasvc/internal/scene"
	"vqasvc/internal/vqa"
)

// Stage names in the task lifecycle.
const (
	StageQueued       = "queued"
	StageAnalyzing    = "analyzing"
	StageGrounding    = "grounding"
	StageCompleted    = "completed"
	StageRejected     = "rejected"
	StageRegenerating = "regenerating"
)

// Answer status values.
const (
	AnswerActive        = "active"
	AnswerStale         = "stale"
	AnswerRejected      = "rejected"
	AnswerSuperseded    = "superseded"
	AnswerClarifyNeeded = "clarification_needed"
)

// StageEntry records one stage transition.
type StageEntry struct {
	Stage string    `json:"stage"`
	At    time.Time `json:"at"`
}

// Answer binds a conclusion to a region, an object version and a time.
type Answer struct {
	ID            string    `json:"id"`
	TaskID        string    `json:"task_id"`
	Text          string    `json:"text"`
	RegionID      string    `json:"region_id,omitempty"`
	ObjectID      string    `json:"object_id,omitempty"`
	ObjectVersion int       `json:"object_version,omitempty"`
	AnsweredAt    time.Time `json:"answered_at"`
	Status        string    `json:"status"`
	Generation    int       `json:"generation"`
}

// Task is one VQA request with staged status.
type Task struct {
	ID              string       `json:"id"`
	SceneID         string       `json:"scene_id"`
	Question        string       `json:"question"`
	Caller          string       `json:"caller"`
	Status          string       `json:"status"`
	ProcessingState string       `json:"processing_state"`
	Stage           string       `json:"stage"`
	StageHistory    []StageEntry `json:"stage_history"`
	Answers         []*Answer    `json:"answers"`
	CreatedAt       time.Time    `json:"created_at"`
	UpdatedAt       time.Time    `json:"updated_at"`
}

// CurrentAnswer returns the latest answer, if any.
func (t *Task) CurrentAnswer() *Answer {
	if len(t.Answers) == 0 {
		return nil
	}
	return t.Answers[len(t.Answers)-1]
}

// ErrNotFound is returned for unknown task IDs.
var ErrNotFound = errors.New("task not found")

// Manager orchestrates scenes, regions, answers and the archive.
type Manager struct {
	mu      sync.Mutex
	seq     int
	tasks   map[string]*Task
	scenes  *scene.Store
	regions *region.Registry
	engine  *vqa.Engine
	archive *archive.Archive
}

// NewManager wires the manager and subscribes to object moves.
func NewManager(scenes *scene.Store, regions *region.Registry, engine *vqa.Engine, arc *archive.Archive) *Manager {
	m := &Manager{
		tasks:   map[string]*Task{},
		scenes:  scenes,
		regions: regions,
		engine:  engine,
		archive: arc,
	}
	scenes.OnMove(m.onObjectMoved)
	return m
}

func (m *Manager) transition(t *Task, stage string, now time.Time) {
	t.Stage = stage
	t.StageHistory = append(t.StageHistory, StageEntry{Stage: stage, At: now})
	t.UpdatedAt = now
}

// Create runs a task through its stages and produces a grounded answer.
func (m *Manager) Create(sceneID, question, caller string) (*Task, error) {
	sc, err := m.scenes.Get(sceneID)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.seq++
	now := time.Now().UTC()
	t := &Task{
		ID:              fmt.Sprintf("task-%d", m.seq),
		SceneID:         sceneID,
		Question:        question,
		Caller:          caller,
		Status:          "open",
		ProcessingState: "processing",
		CreatedAt:       now,
	}
	m.tasks[t.ID] = t
	m.transition(t, StageQueued, now)
	m.transition(t, StageAnalyzing, now)
	res := m.engine.Resolve(sc, question)
	m.transition(t, StageGrounding, now)
	m.addAnswerLocked(t, sc, res, now)
	m.transition(t, StageCompleted, now)
	t.ProcessingState = "idle"
	m.mu.Unlock()
	return t, nil
}

// addAnswerLocked appends an answer grounded to a fresh region.
// Caller must hold m.mu.
func (m *Manager) addAnswerLocked(t *Task, sc *scene.Scene, res vqa.Result, now time.Time) {
	ans := &Answer{
		ID:         fmt.Sprintf("%s-ans-%d", t.ID, len(t.Answers)+1),
		TaskID:     t.ID,
		Text:       res.Text,
		ObjectID:   res.ObjectID,
		AnsweredAt: now,
		Generation: len(t.Answers) + 1,
	}
	switch {
	case res.Ambiguous:
		ans.Status = AnswerClarifyNeeded
	case res.ObjectID == "":
		ans.Status = AnswerActive
	default:
		obj, err := m.scenes.Object(t.SceneID, res.ObjectID)
		if err == nil {
			reg := m.regions.Mint(t.SceneID, obj)
			ans.RegionID = reg.ID
			ans.ObjectVersion = obj.Version
		}
		ans.Status = AnswerActive
	}
	t.Answers = append(t.Answers, ans)
}

// Get returns a task by ID.
func (m *Manager) Get(id string) (*Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[id]
	if !ok {
		return nil, ErrNotFound
	}
	return t, nil
}

// List returns all tasks ordered by ID.
func (m *Manager) List() []*Task {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*Task, 0, len(m.tasks))
	for _, t := range m.tasks {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Reject records a human rejection: the answer is marked rejected, the
// record is archived to JSON, and a fresh answer is regenerated while
// the task's status, processing state and caller are preserved.
func (m *Manager) Reject(taskID, reviewer, reason string) (*Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[taskID]
	if !ok {
		return nil, ErrNotFound
	}
	now := time.Now().UTC()
	cur := t.CurrentAnswer()
	if cur == nil {
		return nil, errors.New("task has no answer to reject")
	}
	cur.Status = AnswerRejected
	rec := archive.RejectionRecord{
		TaskID:   t.ID,
		AnswerID: cur.ID,
		RegionID: cur.RegionID,
		Reviewer: reviewer,
		Reason:   reason,
		Caller:   t.Caller,
		At:       now,
	}
	if err := m.archive.Append(archive.RejectionsFile, rec); err != nil {
		return nil, err
	}
	m.transition(t, StageRejected, now)
	if err := m.regenerateLocked(t, now); err != nil {
		return nil, err
	}
	return t, nil
}

// Regenerate manually triggers regeneration of the current answer.
func (m *Manager) Regenerate(taskID string) (*Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[taskID]
	if !ok {
		return nil, ErrNotFound
	}
	if err := m.regenerateLocked(t, time.Now().UTC()); err != nil {
		return nil, err
	}
	return t, nil
}

// regenerateLocked re-answers against the current scene for the SAME
// object instance. Task status, processing state and caller are kept
// untouched; only stage history and answers advance.
// Caller must hold m.mu.
func (m *Manager) regenerateLocked(t *Task, now time.Time) error {
	sc, err := m.scenes.Get(t.SceneID)
	if err != nil {
		return err
	}
	m.transition(t, StageRegenerating, now)
	cur := t.CurrentAnswer()
	objectID := ""
	if cur != nil {
		objectID = cur.ObjectID
		if cur.Status == AnswerActive || cur.Status == AnswerStale {
			cur.Status = AnswerSuperseded
		}
	}
	var res vqa.Result
	if objectID == "" {
		res = m.engine.Resolve(sc, t.Question)
	} else {
		res = m.engine.Regenerate(sc, t.Question, objectID)
	}
	m.addAnswerLocked(t, sc, res, now)
	m.transition(t, StageCompleted, now)
	return nil
}

// onObjectMoved invalidates the object's regions, archives every stale
// answer reference to JSON, and regenerates the affected answers.
func (m *Manager) onObjectMoved(sceneID string, obj scene.Object) {
	stale := m.regions.InvalidateObject(sceneID, obj.ID, "object_moved")
	if len(stale) == 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	for _, reg := range stale {
		for _, t := range m.tasks {
			cur := t.CurrentAnswer()
			if cur == nil || cur.RegionID != reg.ID || cur.Status != AnswerActive {
				continue
			}
			cur.Status = AnswerStale
			rec := archive.StaleRefRecord{
				TaskID:     t.ID,
				AnswerID:   cur.ID,
				RegionID:   reg.ID,
				ObjectID:   obj.ID,
				OldVersion: reg.ObjectVersion,
				NewVersion: obj.Version,
				Reason:     "object_moved",
				Caller:     t.Caller,
				At:         now,
			}
			if err := m.archive.Append(archive.StaleRefsFile, rec); err != nil {
				continue
			}
			_ = m.regenerateLocked(t, now)
		}
	}
}
