package taskflow

import (
	"errors"
	"testing"
	"time"
)

func TestAdvanceLocksAndHistory(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	task := New("job-1", 4, 2, now)

	snapshot, err := task.Advance(StateRunning, now)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.State != StateRunning || snapshot.Version != 3 {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}

	task.Lock()
	if _, err := task.Advance(StateSucceeded, now); !errors.Is(err, ErrLocked) {
		t.Fatalf("expected ErrLocked, got %v", err)
	}

	task.Unlock()
	snapshot, err = task.Advance(StateSucceeded, now)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.State != StateSucceeded {
		t.Fatalf("expected succeeded, got %s", snapshot.State)
	}
	if len(snapshot.History) != 2 {
		t.Fatalf("expected two history entries, got %d", len(snapshot.History))
	}
}

func TestIllegalTransitionRejected(t *testing.T) {
	now := time.Now()
	task := New("job-2", 1, 1, now)
	if _, err := task.Advance(StateSucceeded, now); !errors.Is(err, ErrIllegalTransition) {
		t.Fatalf("expected ErrIllegalTransition, got %v", err)
	}
}
