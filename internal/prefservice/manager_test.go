package prefservice

import (
	"path/filepath"
	"testing"
	"time"
)

func newTestManager(t *testing.T) (*Manager, *Archive) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "archive.json")
	archive := NewArchive(path)
	manager, err := NewManager(archive)
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}
	clock := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	manager.SetClock(func() time.Time { return clock })
	return manager, archive
}

func TestApplyLongTermAndSessionDoesNotOverride(t *testing.T) {
	manager, archive := newTestManager(t)

	longTerm := Preference{
		UserID: "u1", Kind: KindLanguage, Value: "en",
		Source: SourceExplicit, Scope: ScopeUser,
	}
	outcome, err := manager.Apply(longTerm)
	if err != nil || !outcome.Applied {
		t.Fatalf("long-term apply failed: %+v err=%v", outcome, err)
	}

	session := Preference{
		UserID: "u1", Kind: KindLanguage, Value: "ja",
		Source: SourceSession, Scope: ScopeUser, SessionID: "sess-1",
	}
	outcome, err = manager.Apply(session)
	if err != nil {
		t.Fatalf("session apply error: %v", err)
	}
	if outcome.Applied {
		t.Fatal("session selection must not override long-term setting")
	}

	resolution, _ := manager.ResolveUser("u1", KindLanguage)
	if resolution.Selected == nil || resolution.Selected.Value != "en" {
		t.Fatalf("long-term value must remain selected, got %+v", resolution.Selected)
	}

	doc, err := archive.Load()
	if err != nil {
		t.Fatalf("load archive: %v", err)
	}
	if len(doc.Conflicts) == 0 {
		t.Fatal("rejected session selection must be archived as conflict")
	}
	last := doc.Conflicts[len(doc.Conflicts)-1]
	if last.Run != 2 || last.Version != 2 {
		t.Fatalf("conflict must retain run/version, got run=%d version=%d", last.Run, last.Version)
	}
}

func TestArchivedPreferenceKeepsDiffAndRunVersion(t *testing.T) {
	manager, archive := newTestManager(t)

	first := Preference{
		UserID: "u1", Kind: KindTimezone, Value: "UTC",
		Source: SourceExplicit, Scope: ScopeUser,
	}
	if _, err := manager.Apply(first); err != nil {
		t.Fatal(err)
	}
	second := first
	second.Value = "Asia/Shanghai"
	outcome, err := manager.Apply(second)
	if err != nil {
		t.Fatal(err)
	}
	if len(outcome.Archived) != 1 {
		t.Fatalf("expected one archived record, got %d", len(outcome.Archived))
	}
	archived := outcome.Archived[0]
	if archived.OldValue != "UTC" || archived.NewValue != "Asia/Shanghai" {
		t.Fatalf("diff not retained: %+v", archived)
	}

	doc, err := archive.Load()
	if err != nil {
		t.Fatal(err)
	}
	if doc.Run != 2 || doc.Version != 2 {
		t.Fatalf("archive header must track run/version, got %+v", doc)
	}
	if len(doc.ArchivedPreferences) != 1 {
		t.Fatalf("expected archived preference in JSON, got %d", len(doc.ArchivedPreferences))
	}
}

func TestRunAndVersionMonotonicAcrossRejectsAndApplies(t *testing.T) {
	manager, _ := newTestManager(t)

	longTerm := Preference{UserID: "u9", Kind: KindLanguage, Value: "en", Source: SourceExplicit, Scope: ScopeUser}
	if _, err := manager.Apply(longTerm); err != nil {
		t.Fatal(err)
	}
	session := Preference{UserID: "u9", Kind: KindLanguage, Value: "fr", Source: SourceSession, Scope: ScopeUser, SessionID: "s"}
	outcome, err := manager.Apply(session)
	if err != nil {
		t.Fatal(err)
	}
	if outcome.Run != 2 || outcome.Version != 2 || manager.Run() != 2 || manager.Version() != 2 {
		t.Fatalf("run/version must advance even on reject, got %+v", outcome)
	}
}
