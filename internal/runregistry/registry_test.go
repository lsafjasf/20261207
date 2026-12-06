package runregistry

import (
	"errors"
	"testing"
	"time"

	"mutriage/domain"
)

func TestRunNumbersIncrementAndBindVersion(t *testing.T) {
	reg := New()
	at := time.Now()

	if _, err := reg.Start("", at, ""); !errors.Is(err, ErrEmptyTestVersion) {
		t.Fatalf("empty version err = %v, want ErrEmptyTestVersion", err)
	}

	run1, err := reg.Start("tv-1", at, "first")
	if err != nil {
		t.Fatal(err)
	}
	run2, err := reg.Start("tv-2", at, "second")
	if err != nil {
		t.Fatal(err)
	}
	if run1.Number != 1 || run2.Number != 2 {
		t.Fatalf("numbers = %d,%d, want 1,2", run1.Number, run2.Number)
	}

	latest, ok := reg.Latest()
	if !ok || latest.Number != 2 || latest.TestVersion != "tv-2" {
		t.Fatalf("latest = %+v ok=%v", latest, ok)
	}

	if got, ok := reg.Get(1); !ok || got.TestVersion != "tv-1" {
		t.Fatalf("get(1) = %+v ok=%v", got, ok)
	}
	if _, ok := reg.Get(99); ok {
		t.Fatal("missing run should report ok=false")
	}
}

func TestLoadRebuildsNumbering(t *testing.T) {
	reg := New()
	reg.Load([]domain.Run{
		{Number: 7, TestVersion: "tv-7", StartedAt: time.Now()},
		{Number: 3, TestVersion: "tv-3", StartedAt: time.Now()},
	})
	latest, ok := reg.Latest()
	if !ok || latest.Number != 7 {
		t.Fatalf("latest after load = %+v ok=%v", latest, ok)
	}
	next, err := reg.Start("tv-x", time.Now(), "")
	if err != nil {
		t.Fatal(err)
	}
	if next.Number != 8 {
		t.Fatalf("next number = %d, want 8", next.Number)
	}
}
