package triage

import (
	"errors"
	"testing"
	"time"

	"mutriage/domain"
)

func mutant() domain.Mutant {
	return domain.Mutant{ID: "m1", ChangeID: "c1",
		File: domain.FileVersion{Path: "a.go", Version: "v1", SHA256: "h"}}
}

func result(verdict domain.MutantStatus, version string) domain.MutationResult {
	return domain.MutationResult{
		MutantID: "m1",
		Run:      domain.Run{Number: 1, TestVersion: version},
		Results:  []domain.TestResult{{TestID: "t1", Status: domain.StatusPass}},
		Verdict:  verdict,
	}
}

func TestOpenRejectsKilledAndNotRun(t *testing.T) {
	store := New()
	at := time.Now()

	if _, err := store.Open(mutant(), result(domain.MutantKilled, "tv"), at); !errors.Is(err, ErrKilledMutant) {
		t.Fatalf("killed err = %v, want ErrKilledMutant", err)
	}
	if _, err := store.Open(mutant(), result(domain.MutantNotRun, "tv"), at); !errors.Is(err, ErrNotRun) {
		t.Fatalf("not-run err = %v, want ErrNotRun", err)
	}

	record, err := store.Open(mutant(), result(domain.MutantTimeoutOnly, "tv"), at)
	if err != nil {
		t.Fatal(err)
	}
	if record.State != domain.TriageOpen || len(record.History) != 1 {
		t.Fatalf("record = %+v", record)
	}
	if _, err := store.Open(mutant(), result(domain.MutantSurvived, "tv"), at); !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("duplicate err = %v, want ErrAlreadyExists", err)
	}
}

func TestIgnoreValidatesReasonAndVersion(t *testing.T) {
	store := New()
	at := time.Now()
	if _, err := store.Open(mutant(), result(domain.MutantSurvived, "tv-1"), at); err != nil {
		t.Fatal(err)
	}

	if _, err := store.Ignore("m1", "", "tv-1", "qa", at); !errors.Is(err, ErrReasonRequired) {
		t.Fatalf("empty reason err = %v", err)
	}
	if _, err := store.Ignore("m1", "why", "", "qa", at); !errors.Is(err, ErrTestVersionRequired) {
		t.Fatalf("empty version err = %v", err)
	}
	if _, err := store.Ignore("m1", "why", "tv-other", "qa", at); !errors.Is(err, ErrVersionMismatch) {
		t.Fatalf("mismatch err = %v", err)
	}

	// 校验失败不得改变状态。
	record, _ := store.Get("m1")
	if record.State != domain.TriageOpen {
		t.Fatalf("state changed after failed validation: %s", record.State)
	}

	ignored, err := store.Ignore("m1", "duplicate check elsewhere", "tv-1", "qa", at)
	if err != nil {
		t.Fatal(err)
	}
	if ignored.State != domain.TriageIgnored || ignored.IgnoreReason == "" {
		t.Fatalf("ignored record = %+v", ignored)
	}

	archived, err := store.MarkArchived("m1", at)
	if err != nil {
		t.Fatal(err)
	}
	if !archived.Archived || archived.ArchivedAt == nil {
		t.Fatalf("archive flags not set: %+v", archived)
	}
	if _, err := store.MarkArchived("m1", at); err == nil {
		t.Fatal("re-archiving should fail")
	}
}

func TestArchiveRequiresIgnoredState(t *testing.T) {
	store := New()
	at := time.Now()
	_, _ = store.Open(mutant(), result(domain.MutantSurvived, "tv"), at)
	if _, err := store.MarkArchived("m1", at); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("archive open record err = %v, want ErrInvalidTransition", err)
	}

	if _, err := store.MarkFixed("m1", "dev", at); err != nil {
		t.Fatal(err)
	}
	if _, err := store.MarkArchived("m1", at); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("archive fixed record err = %v", err)
	}
}
