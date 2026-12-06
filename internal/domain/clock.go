package domain

import "time"

// Clock abstracts time so lease expiry and revocation stay deterministic.
type Clock interface {
	Now() time.Time
}

// SystemClock reads the wall clock.
type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now() }

// FakeClock is moved manually in tests and the demo.
type FakeClock struct {
	t time.Time
}

func NewFakeClock(t time.Time) *FakeClock { return &FakeClock{t: t} }

func (c *FakeClock) Now() time.Time { return c.t }

// Advance moves the fake clock forward.
func (c *FakeClock) Advance(d time.Duration) { c.t = c.t.Add(d) }
