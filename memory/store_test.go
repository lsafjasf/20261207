package memory

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testPerms() RoleMap {
	return RoleMap{
		"ops":    {RoleOperator},
		"system": {RoleOperator},
		"alice":  {RoleUser},
	}
}

func waitCond(t *testing.T, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for:", msg)
}

func TestPutValidation(t *testing.T) {
	s := NewStore(testPerms(), nil)
	if err := s.Put(Entry{ID: "e1", TaskID: "t", Kind: KindExecution}); !errors.Is(err, ErrEvidenceRequired) {
		t.Fatalf("want ErrEvidenceRequired, got %v", err)
	}
	err := s.Put(Entry{ID: "e1", TaskID: "t", Kind: KindExecution, Evidence: "log"})
	if !errors.Is(err, ErrRetentionRequired) {
		t.Fatalf("want ErrRetentionRequired, got %v", err)
	}
	if err := s.Put(Entry{ID: "x", TaskID: "t", Kind: "bogus"}); err == nil {
		t.Fatal("want error for unknown kind")
	}
	mustPut(t, s, Entry{ID: "p1", TaskID: "t", Kind: KindPreference})
	if e, _ := s.Get("p1"); !e.ExpiresAt.IsZero() {
		t.Fatal("preference must be permanent")
	}
}

func mustPut(t *testing.T, s *Store, e Entry) {
	t.Helper()
	if err := s.Put(e); err != nil {
		t.Fatalf("Put %s: %v", e.ID, err)
	}
}

func TestCountdownCleanupKeepsPreferences(t *testing.T) {
	s := NewStore(testPerms(), nil)
	mustPut(t, s, Entry{ID: "d1", TaskID: "t", Kind: KindDraft})
	mustPut(t, s, Entry{ID: "p1", TaskID: "t", Kind: KindPreference})
	mustPut(t, s, Entry{ID: "e1", TaskID: "t", Kind: KindExecution,
		Evidence: "log", Retention: time.Hour})

	s.EndTask("t", 60*time.Millisecond)
	waitCond(t, func() bool { _, ok := s.Get("d1"); return !ok }, "draft cleanup")

	if _, ok := s.Get("p1"); !ok {
		t.Fatal("preference must survive cleanup")
	}
	if _, ok := s.Get("e1"); !ok {
		t.Fatal("execution within retention must survive first pass")
	}
}

func TestInterruptResumePreservesRemaining(t *testing.T) {
	s := NewStore(testPerms(), nil)
	mustPut(t, s, Entry{ID: "d1", TaskID: "t", Kind: KindDraft})
	s.EndTask("t", 200*time.Millisecond)

	time.Sleep(50 * time.Millisecond)
	s.Interrupt("t", "test interrupt")
	before, _ := s.Get("d1")

	time.Sleep(300 * time.Millisecond) // paused: countdown must not fire
	if _, ok := s.Get("d1"); !ok {
		t.Fatal("draft purged while interrupted")
	}
	s.Resume("t")
	after, _ := s.Get("d1")
	if !after.ExpiresAt.After(before.ExpiresAt) {
		t.Fatal("resume must shift expiry by the paused duration")
	}
	waitCond(t, func() bool { _, ok := s.Get("d1"); return !ok }, "cleanup after resume")
}

func TestExtendRequiresOperatorAndArchives(t *testing.T) {
	dir := t.TempDir()
	arch, err := NewArchiver(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	s := NewStore(testPerms(), arch)
	mustPut(t, s, Entry{ID: "d1", TaskID: "t", Kind: KindDraft})
	mustPut(t, s, Entry{ID: "p1", TaskID: "t", Kind: KindPreference})
	s.EndTask("t", time.Hour)

	if _, err := s.Extend("alice", "d1", time.Minute); !errors.Is(err, ErrPermission) {
		t.Fatalf("want ErrPermission, got %v", err)
	}
	if _, err := s.Extend("ops", "p1", time.Minute); !errors.Is(err, ErrPermanentEntry) {
		t.Fatalf("want ErrPermanentEntry, got %v", err)
	}
	rec, err := s.Extend("ops", "d1", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if !rec.NewExpiry.Equal(rec.OldExpiry.Add(time.Minute)) {
		t.Fatal("new expiry mismatch")
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "extensions-batch-*.json"))
	if len(matches) != 1 {
		t.Fatalf("want 1 extension batch file, got %v", matches)
	}
}

func TestCleanupChecksPermissionAndLeases(t *testing.T) {
	dir := t.TempDir()
	arch, err := NewArchiver(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	s := NewStore(testPerms(), arch)
	mustPut(t, s, Entry{ID: "d1", TaskID: "t", Kind: KindDraft})
	s.EndTask("t", time.Hour)
	s.AddLease(Lease{ID: "L1", TaskID: "t", Resource: "gpu-0",
		ExpiresAt: time.Now().Add(time.Hour)})

	if _, err := s.Cleanup("alice", "t"); !errors.Is(err, ErrPermission) {
		t.Fatalf("want ErrPermission, got %v", err)
	}
	if _, err := s.Cleanup("ops", "t"); !errors.Is(err, ErrActiveLease) {
		t.Fatalf("want ErrActiveLease, got %v", err)
	}
	s.ReleaseLease("L1")
	rec, err := s.Cleanup("ops", "t")
	if err != nil {
		t.Fatal(err)
	}
	if !rec.PermissionOK || !rec.LeasesVerified {
		t.Fatal("record must confirm permission and lease verification")
	}
	if rec.CleanedAt.IsZero() {
		t.Fatal("record must carry the cleanup time")
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "cleanups-batch-*.json"))
	if len(matches) != 1 {
		t.Fatalf("want 1 cleanup batch file, got %v", matches)
	}
	data, _ := os.ReadFile(matches[0])
	if !strings.Contains(string(data), `"cleanedAt"`) {
		t.Fatal("cleanup batch must contain cleanedAt")
	}
}

func TestNoAutoTransferToLongTerm(t *testing.T) {
	s := NewStore(testPerms(), nil)
	mustPut(t, s, Entry{ID: "d1", TaskID: "t", Kind: KindDraft})
	s.EndTask("t", 30*time.Millisecond)
	waitCond(t, func() bool { _, ok := s.Get("d1"); return !ok }, "draft cleanup")
	for _, e := range s.List("t") {
		if e.Kind == KindPreference && e.ID == "d1" {
			t.Fatal("draft must never be auto-promoted to preference")
		}
	}
}

func TestArchiverBatches(t *testing.T) {
	dir := t.TempDir()
	arch, err := NewArchiver(dir, 2)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := arch.LogCleanup(CleanupRecord{TaskID: "t", CleanedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	if err := arch.Flush(); err != nil {
		t.Fatal(err)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "cleanups-batch-*.json"))
	if len(matches) != 2 { // batch of 2 + flushed remainder
		t.Fatalf("want 2 batch files, got %v", matches)
	}
}
