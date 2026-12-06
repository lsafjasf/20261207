package resource

import (
	"context"
	"testing"
	"time"
)

func TestTryAcquireHonorsContentionBudget(t *testing.T) {
	lock := New("shared-resource-lock")
	if wait, ok, _ := lock.TryAcquire(5 * time.Millisecond); !ok || wait > 5*time.Millisecond {
		t.Fatalf("free lock should be acquired immediately, wait=%v ok=%t", wait, ok)
	}
	lock.Release()

	ctx := context.Background()
	if _, ok := lock.Acquire(ctx); !ok {
		t.Fatal("expected to hold the lock")
	}
	wait, acquired, at := lock.TryAcquire(20 * time.Millisecond)
	if acquired {
		t.Fatal("lock should not be acquired while another holder owns it")
	}
	if wait < 19*time.Millisecond || !at.IsZero() {
		t.Fatalf("expected a timed-out wait near the budget, got wait=%v at=%v", wait, at)
	}
	lock.Release()
}

func TestContenderReleaseUnblocksWait(t *testing.T) {
	lock := New("shared-resource-lock")
	ctx := context.Background()
	if _, ok := lock.Acquire(ctx); !ok {
		t.Fatal("expected to hold the lock")
	}
	released := make(chan struct{})
	go func() {
		time.Sleep(5 * time.Millisecond)
		lock.Release()
		close(released)
	}()
	wait, acquired, at := lock.TryAcquire(50 * time.Millisecond)
	if !acquired || at.IsZero() {
		t.Fatalf("wait should succeed after release: wait=%v acquired=%t", wait, acquired)
	}
	if wait < 4*time.Millisecond {
		t.Fatalf("wait should include hold time, got %v", wait)
	}
	<-released
	lock.Release()
}
