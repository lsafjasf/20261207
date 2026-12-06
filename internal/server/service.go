// Package server exposes the task-memory service over HTTP with versioned,
// citation-bearing responses.
package server

import (
	"errors"
	"fmt"
	"time"

	"taskmemory/internal/memory"
	"taskmemory/internal/mock"
	"taskmemory/internal/persistence"
)

// ServiceVersion is the API/service revision returned on every response.
const ServiceVersion = "taskmemory/1.0.0"

// Config holds file locations and clock injection.
type Config struct {
	CheckpointPath string
	RecoveryPath   string
	ArchivePath    string
	Policy         memory.RetentionPolicy
	Now            func() time.Time
}

// Service coordinates memory, durable storage, and the mock source.
type Service struct {
	store   *memory.Store
	persist *persistence.Store
	mock    *mock.Source
	cfg     Config
	now     func() time.Time
}

// New creates a service with an attached mock source.
func New(cfg Config, source *mock.Source) *Service {
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	return &Service{
		store:   memory.New(cfg.Policy, now),
		persist: persistence.NewStore(cfg.CheckpointPath, now),
		mock:    source,
		cfg:     cfg,
		now:     now,
	}
}

// Recover loads the checkpoint, validates its checksum, rebuilds memory, and
// delivers the validated recovered data to the recovery JSON file.
func (s *Service) Recover() error {
	snap, err := s.persist.Load()
	if err != nil {
		if errors.Is(err, persistence.ErrChecksum) || errors.Is(err, persistence.ErrVersion) {
			return fmt.Errorf("recovery aborted: %w", err)
		}
		return err
	}
	s.store = memory.FromSnapshot(snap, s.cfg.Policy, s.now)
	return persistence.DeliverRecovery(s.cfg.RecoveryPath, snap, s.cfg.CheckpointPath, s.now())
}

func (s *Service) save() error {
	return s.persist.Save(s.store.Snapshot())
}

// Submit stores one external message and persists the resulting state.
func (s *Service) Submit(m memory.Message) (memory.Result, error) {
	res := s.store.Submit(m)
	if err := s.save(); err != nil {
		return res, err
	}
	return res, nil
}

// IngestMock pulls the next mock message and submits it.
func (s *Service) IngestMock() (memory.Message, memory.Result, error) {
	msg, err := s.mock.Next()
	if err != nil {
		return memory.Message{}, memory.Result{}, err
	}
	res, err := s.Submit(msg)
	return msg, res, err
}

// RewindMock starts a new mock delivery run (replayed duplicates).
func (s *Service) RewindMock() int { return s.mock.Rewind() }

// Complete finishes a task and persists the terminal state.
func (s *Service) Complete(taskID string) (*memory.TaskState, error) {
	task, ok := s.store.Complete(taskID, s.now())
	if !ok {
		return nil, fmt.Errorf("%w: %s", memory.ErrUnknownTask, taskID)
	}
	return task, s.save()
}

// Sweep runs retention cleanup and delivers archived tasks to JSON.
func (s *Service) Sweep() ([]*memory.TaskState, error) {
	archived := s.store.Sweep(s.now())
	if err := s.save(); err != nil {
		return archived, err
	}
	if err := persistence.DeliverArchive(s.cfg.ArchivePath, archived, s.now()); err != nil {
		return archived, err
	}
	return archived, nil
}

// Task returns a copied task and its citation sources.
func (s *Service) Task(taskID string) (*memory.TaskState, []memory.SourceRef, bool) {
	task, ok := s.store.View(taskID)
	if !ok {
		return nil, nil, false
	}
	citations, _ := s.store.Citations(taskID)
	return task, citations, true
}

// Tombstone reports a swept/completed task marker.
func (s *Service) Tombstone(taskID string) (memory.Tombstone, bool) {
	return s.store.Tombstone(taskID)
}

// Tasks lists live task IDs.
func (s *Service) Tasks() []string { return s.store.TaskIDs() }

// Store exposes the underlying memory for testing/demo orchestration.
func (s *Service) Store() *memory.Store { return s.store }
