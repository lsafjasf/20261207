package triage

import (
	"testing"
	"time"

	"mutriage/domain"
)

func TestAcceptFixTransitionsAndHistory(t *testing.T) {
	store := New()
	at := time.Now()
	if _, err := store.Open(mutant(), result(domain.MutantSurvived, "tv"), at); err != nil {
		t.Fatal(err)
	}

	accepted, err := store.Accept("m1", "reviewer", at)
	if err != nil {
		t.Fatal(err)
	}
	if accepted.State != domain.TriageAccepted {
		t.Fatalf("state = %s, want accepted", accepted.State)
	}
	// 重复流转到同一状态应报错。
	if _, err := store.Accept("m1", "reviewer", at); err == nil {
		t.Fatal("duplicate accept should error")
	}

	got, err := store.Get("m1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.History) != 2 {
		t.Fatalf("history events = %d, want 2", len(got.History))
	}

	listed := store.List()
	if len(listed) != 1 || listed[0].ID != "tr-m1" {
		t.Fatalf("list = %+v", listed)
	}

	// 已接受的记录不允许归档（只有 ignored 可以）。
	if _, err := store.MarkArchived("m1", at); err == nil {
		t.Fatal("archiving accepted record should fail")
	}
}

func TestFixTransitionAndMissingRecord(t *testing.T) {
	store := New()
	at := time.Now()
	_, _ = store.Open(mutant(), result(domain.MutantTimeoutOnly, "tv"), at)

	fixed, err := store.MarkFixed("m1", "dev", at)
	if err != nil {
		t.Fatal(err)
	}
	if fixed.State != domain.TriageFixed {
		t.Fatalf("state = %s, want fixed", fixed.State)
	}

	for _, fn := range []func() error{
		func() error { _, e := store.Get("ghost"); return e },
		func() error { _, e := store.Ignore("ghost", "r", "tv", "a", at); return e },
		func() error { _, e := store.MarkFixed("ghost", "a", at); return e },
		func() error { _, e := store.Accept("ghost", "a", at); return e },
		func() error { _, e := store.MarkArchived("ghost", at); return e },
		func() error { _, e := store.RevertArchive("ghost", at); return e },
	} {
		if err := fn(); err == nil {
			t.Fatal("missing record should return error")
		}
	}
}
