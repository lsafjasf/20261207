// Package resource models a shared resource whose lock is a first-class
// source of test instability.
package resource

import (
	"context"
	"time"
)

type Lock struct {
	name   string
	tokens chan struct{}
}

func New(name string) *Lock {
	l := &Lock{name: name, tokens: make(chan struct{}, 1)}
	l.tokens <- struct{}{}
	return l
}

func (l *Lock) Name() string { return l.name }

// Acquire blocks until the lock is available or ctx is done.
func (l *Lock) Acquire(ctx context.Context) (time.Time, bool) {
	select {
	case <-l.tokens:
		return time.Now(), true
	case <-ctx.Done():
		return time.Time{}, false
	}
}

func (l *Lock) Release() {
	select {
	case l.tokens <- struct{}{}:
	default:
	}
}

// TryAcquire waits up to budget. The returned wait always covers the whole
// acquisition interval, including the timeout case.
func (l *Lock) TryAcquire(budget time.Duration) (wait time.Duration, acquired bool, at time.Time) {
	start := time.Now()
	if budget <= 0 {
		select {
		case <-l.tokens:
			return time.Since(start), true, time.Now()
		default:
			return time.Since(start), false, time.Time{}
		}
	}
	timer := time.NewTimer(budget)
	defer timer.Stop()
	select {
	case <-l.tokens:
		return time.Since(start), true, time.Now()
	case <-timer.C:
		return time.Since(start), false, time.Time{}
	}
}
