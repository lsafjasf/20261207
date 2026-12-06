package prefservice

import (
	"testing"
	"time"
)

func pref(id, userID string, kind Kind, value string, source Source, scope Scope, updated time.Time) *Preference {
	return &Preference{
		ID: id, UserID: userID, Kind: kind, Value: value,
		Source: source, Scope: scope, UpdatedAt: updated,
	}
}

func TestRankExplicitBeforeRecentBeforeSession(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	candidates := []*Preference{
		pref("session", "u1", KindLanguage, "fr", SourceSession, ScopeUser, now),
		pref("recent", "u1", KindLanguage, "de", SourceRecent, ScopeUser, now),
		pref("explicit", "u1", KindLanguage, "en", SourceExplicit, ScopeUser, now),
	}
	ranked := Rank(candidates)
	if ranked[0].ID != "explicit" || ranked[1].ID != "recent" || ranked[2].ID != "session" {
		t.Fatalf("unexpected order: %s,%s,%s", ranked[0].ID, ranked[1].ID, ranked[2].ID)
	}
}

func TestRankNarrowerScopeWinsWithinSource(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	candidates := []*Preference{
		pref("global", "u1", KindTimezone, "UTC", SourceExplicit, ScopeGlobal, now),
		pref("app", "u1", KindTimezone, "Europe/Berlin", SourceExplicit, ScopeApp, now),
		pref("user", "u1", KindTimezone, "Asia/Shanghai", SourceExplicit, ScopeUser, now),
	}
	ranked := Rank(candidates)
	if ranked[0].Value != "Asia/Shanghai" || ranked[1].Value != "Europe/Berlin" || ranked[2].Value != "UTC" {
		t.Fatalf("unexpected scope order: %v,%v,%v", ranked[0].Value, ranked[1].Value, ranked[2].Value)
	}
}

func TestRankRecentTimestampBreaksTie(t *testing.T) {
	older := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	candidates := []*Preference{
		pref("old", "u1", KindSalutation, "formal", SourceRecent, ScopeUser, older),
		pref("new", "u1", KindSalutation, "casual", SourceRecent, ScopeUser, newer),
	}
	ranked := Rank(candidates)
	if ranked[0].ID != "new" {
		t.Fatalf("expected newest record first, got %s", ranked[0].ID)
	}
}

func TestSessionCannotOutrankLongTerm(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	longTerm := pref("long", "u1", KindLanguage, "en", SourceExplicit, ScopeUser, now)
	session := pref("temp", "u1", KindLanguage, "ja", SourceSession, ScopeUser, now.Add(time.Hour))
	ranked := Rank([]*Preference{session, longTerm})
	if ranked[0].ID != "long" {
		t.Fatalf("long-term record must win, got %s", ranked[0].ID)
	}
	conflicts := CollectConflicts(KindLanguage, ranked, 7, 3, now)
	if len(conflicts) != 1 {
		t.Fatalf("expected one conflict, got %d", len(conflicts))
	}
	if conflicts[0].Run != 7 || conflicts[0].Version != 3 {
		t.Fatalf("conflict must retain run/version, got %+v", conflicts[0])
	}
	if conflicts[0].Reason == "" {
		t.Fatal("conflict reason must explain precedence")
	}
}
