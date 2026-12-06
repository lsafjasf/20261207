package service

import (
	"errors"
	"testing"

	"mutriage/domain"
	"mutriage/internal/triage"
)

func TestIgnoreValidationAndArchiveLifecycle(t *testing.T) {
	svc, run := newTestService(t)
	if _, _, err := svc.RunAll(run.Number); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.OpenTriage("m-survive"); err != nil {
		t.Fatal(err)
	}

	// 理由缺失：拒绝。
	if _, err := svc.IgnoreTriage("m-survive", "", "tv1", "qa"); !errors.Is(err, triage.ErrReasonRequired) {
		t.Fatalf("empty reason err = %v", err)
	}
	// 测试版本不匹配：拒绝。
	if _, err := svc.IgnoreTriage("m-survive", "why", "tv-wrong", "qa"); !errors.Is(err, triage.ErrVersionMismatch) {
		t.Fatalf("mismatch err = %v", err)
	}
	// 未忽略直接归档：拒绝。
	if _, err := svc.ArchiveIgnore("m-survive"); !errors.Is(err, triage.ErrInvalidTransition) {
		t.Fatalf("premature archive err = %v", err)
	}

	if _, err := svc.IgnoreTriage("m-survive", "covered by gateway guard", "tv1", "qa"); err != nil {
		t.Fatal(err)
	}
	archived, err := svc.ArchiveIgnore("m-survive")
	if err != nil {
		t.Fatal(err)
	}
	if !archived.Archived || archived.TestVersion != "tv1" {
		t.Fatalf("archived record wrong: %+v", archived)
	}

	// 归档文件真实落盘且只含一条历史记录。
	archive, found, err := svc.LoadArchive()
	if err != nil || !found || len(archive.Records) != 1 {
		t.Fatalf("archive = %+v found=%v err=%v", archive, found, err)
	}
	// 重复归档被拒绝。
	if _, err := svc.ArchiveIgnore("m-survive"); !errors.Is(err, triage.ErrAlreadyArchived) {
		t.Fatalf("re-archive err = %v", err)
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	svc, run := newTestService(t)
	if _, _, err := svc.RunAll(run.Number); err != nil {
		t.Fatal(err)
	}
	fv := domain.FileVersion{Path: "x.go", Version: "v1", SHA256: "h1"}
	if _, _, err := svc.RecordCoverage(fv, run.Number, []int{1, 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.OpenTriage("m-timeout"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Save(); err != nil {
		t.Fatal(err)
	}

	mock := svc.mock
	restored := New(svc.dir, mock).WithClock(svc.clock)
	found, err := restored.Load()
	if err != nil || !found {
		t.Fatalf("load found=%v err=%v", found, err)
	}
	if len(restored.ListMutants()) != 3 {
		t.Fatalf("mutants after reload = %d, want 3", len(restored.ListMutants()))
	}
	history, err := restored.MutationHistory("m-timeout")
	if err != nil || len(history) != 1 ||
		history[0].Verdict != domain.MutantTimeoutOnly {
		t.Fatalf("history after reload = %+v err=%v", history, err)
	}
	if len(restored.CoverageHistory(fv)) != 1 {
		t.Fatal("coverage history lost after reload")
	}
	if got := restored.ListTriage(); len(got) != 1 || got[0].State != domain.TriageOpen {
		t.Fatalf("triage after reload = %+v", got)
	}

	// 运行编号在恢复后继续递增，不复用旧编号。
	next, err := restored.StartRun("tv2", "")
	if err != nil || next.Number != run.Number+1 {
		t.Fatalf("next run = %+v err=%v", next, err)
	}
}

func TestUncoveredPathsScopedByFileVersion(t *testing.T) {
	svc, run := newTestService(t)
	v1 := domain.FileVersion{Path: "x.go", Version: "v1", SHA256: "h1"}
	snap1, uncovered1, err := svc.RecordCoverage(v1, run.Number, []int{1, 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(uncovered1) == 0 {
		t.Fatal("expected uncovered paths for lines 3-5")
	}
	if snap1.CoveragePct != 0.4 {
		t.Fatalf("coverage = %v, want 0.4", snap1.CoveragePct)
	}

	// 同一版本再次记录同一运行应幂等，不产生重复未覆盖条目。
	if _, dup, err := svc.RecordCoverage(v1, run.Number, []int{1, 2}); err != nil || len(dup) != 0 {
		t.Fatalf("idempotency dup=%d err=%v", len(dup), err)
	}

	v2 := domain.FileVersion{Path: "x.go", Version: "v2", SHA256: "h2"}
	if err := svc.RegisterChange(domain.Change{
		ID: "c2", File: v2, Lines: []domain.LineRange{{Start: 1, End: 5}}, Summary: "v2",
	}); err != nil {
		t.Fatal(err)
	}
	run2, err := svc.StartRun("tv2", "")
	if err != nil {
		t.Fatal(err)
	}
	_, uncovered2, err := svc.RecordCoverage(v2, run2.Number, []int{1, 2, 3, 4, 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(uncovered2) != 0 {
		t.Fatalf("v2 should be fully covered, got %d uncovered", len(uncovered2))
	}

	// v1 的历史未覆盖路径仍然保留，不被 v2 覆盖。
	v1Items := svc.UncoveredByVersion(v1)
	if len(v1Items) != len(uncovered1) {
		t.Fatalf("v1 uncovered history = %d, want %d", len(v1Items), len(uncovered1))
	}
	if v1Items[0].SnapshotID == "" || v1Items[0].RunNumber != run.Number {
		t.Fatalf("v1 item lost snapshot metadata: %+v", v1Items[0])
	}
}
