package memory

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func newTestService(t *testing.T) (*Service, *MockClock) {
	t.Helper()
	mc := NewMockClock(t0)
	svc, err := NewService(mc, nil)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return svc, mc
}

func mustAdd(t *testing.T, svc *Service, key, value string, from time.Time) *Fact {
	t.Helper()
	f, _, err := svc.AddFact(key, value, from, nil)
	if err != nil {
		t.Fatalf("AddFact(%s): %v", key, err)
	}
	return f
}

func TestSupersedeTruncatesOldValidity(t *testing.T) {
	svc, mc := newTestService(t)
	old := mustAdd(t, svc, "city", "北京", t0)
	mc.Advance(24 * time.Hour)
	nf, _, err := svc.AddFact("city", "上海", mc.Now(), nil)
	if err != nil {
		t.Fatalf("AddFact: %v", err)
	}
	if nf.Version != 2 || nf.Supersedes != old.ID {
		t.Fatalf("replacement relation wrong: %+v", nf)
	}
	if old.SupersededBy != nf.ID {
		t.Fatalf("old fact not linked to replacement: %+v", old)
	}
	if old.ValidTo == nil || !old.ValidTo.Equal(nf.ValidFrom) {
		t.Fatalf("old validity not truncated: %+v", old.ValidTo)
	}
	if old.Value != "北京" {
		t.Fatalf("old value not preserved: %q", old.Value)
	}
}

func TestBatchGetReturnsCurrentVersion(t *testing.T) {
	svc, mc := newTestService(t)
	mustAdd(t, svc, "city", "北京", t0)
	mustAdd(t, svc, "team", "A", t0)
	mc.Advance(time.Hour)
	mustAdd(t, svc, "city", "上海", mc.Now())
	got := svc.BatchGet([]string{"city", "team", "missing"})
	if got["city"].Value != "上海" || got["city"].Version != 2 {
		t.Fatalf("batch did not return current version: %+v", got["city"])
	}
	if got["team"].Value != "A" {
		t.Fatalf("unrelated fact changed: %+v", got["team"])
	}
	if _, ok := got["missing"]; ok {
		t.Fatal("unknown key must not appear in batch result")
	}
}

func TestFactExpiresByValidTo(t *testing.T) {
	svc, mc := newTestService(t)
	end := t0.Add(time.Hour)
	if _, _, err := svc.AddFact("promo", "v1", t0, &end); err != nil {
		t.Fatalf("AddFact: %v", err)
	}
	if got := svc.BatchGet([]string{"promo"}); got["promo"] == nil {
		t.Fatal("fact should be valid before valid_to")
	}
	mc.Advance(2 * time.Hour)
	if got := svc.BatchGet([]string{"promo"}); len(got) != 0 {
		t.Fatalf("expired fact entered batch result: %+v", got)
	}
}

func TestNewFactExpiresOnlyRelatedAnswers(t *testing.T) {
	svc, mc := newTestService(t)
	mustAdd(t, svc, "city", "北京", t0)
	mustAdd(t, svc, "team", "A", t0)
	aCity, err := svc.NewAnswer("住哪？", []string{"city"})
	if err != nil {
		t.Fatalf("NewAnswer: %v", err)
	}
	aTeam, err := svc.NewAnswer("哪个队？", []string{"team"})
	if err != nil {
		t.Fatalf("NewAnswer: %v", err)
	}
	mc.Advance(time.Hour)
	nf := mustAdd(t, svc, "city", "上海", mc.Now())
	got, _ := svc.Answer(aCity.ID)
	if !got.Expired || got.ExpiredBy != nf.ID {
		t.Fatalf("related answer not expired: %+v", got)
	}
	if got.Context[0].Value != "北京" || got.Context[0].Version != 1 {
		t.Fatalf("historical snapshot not preserved: %+v", got.Context[0])
	}
	other, _ := svc.Answer(aTeam.ID)
	if other.Expired {
		t.Fatalf("unrelated answer must stay valid: %+v", other)
	}
}

func TestExpiredFactExcludedFromNewAnswer(t *testing.T) {
	svc, mc := newTestService(t)
	mustAdd(t, svc, "city", "北京", t0)
	mc.Advance(time.Hour)
	mustAdd(t, svc, "city", "上海", mc.Now())
	a, err := svc.NewAnswer("现在住哪？", []string{"city"})
	if err != nil {
		t.Fatalf("NewAnswer: %v", err)
	}
	if len(a.Context) != 1 || a.Context[0].Value != "上海" || a.Context[0].Version != 2 {
		t.Fatalf("expired fact leaked into new answer context: %+v", a.Context)
	}
}

func TestVerifyRecordsFailureWithVersions(t *testing.T) {
	svc, mc := newTestService(t)
	mustAdd(t, svc, "city", "北京", t0)
	a, err := svc.NewAnswer("住哪？", []string{"city"})
	if err != nil {
		t.Fatalf("NewAnswer: %v", err)
	}
	if failures, err := svc.VerifyAnswer(a.ID); err != nil || len(failures) != 0 {
		t.Fatalf("fresh answer should verify clean: %v %+v", err, failures)
	}
	mc.Advance(time.Hour)
	mustAdd(t, svc, "city", "上海", mc.Now())
	failures, err := svc.VerifyAnswer(a.ID)
	if err != nil {
		t.Fatalf("VerifyAnswer: %v", err)
	}
	if len(failures) != 1 {
		t.Fatalf("want 1 failure, got %+v", failures)
	}
	f := failures[0]
	if f.AnswerVersion != 1 || f.CurrentVersion != 2 {
		t.Fatalf("failure must record both versions: %+v", f)
	}
	if f.AnswerValue != "北京" || f.CurrentValue != "上海" {
		t.Fatalf("failure must record old and current values: %+v", f)
	}
	if len(svc.Failures()) != 1 {
		t.Fatalf("failures not kept in service: %+v", svc.Failures())
	}
}

func TestMockClockReplaysRetroactiveConflict(t *testing.T) {
	svc, mc := newTestService(t)
	old := mustAdd(t, svc, "city", "北京", t0)
	mc.Set(t0.Add(48 * time.Hour))
	past := t0.Add(24 * time.Hour)
	nf, conflicts, err := svc.AddFact("city", "上海", past, nil)
	if err != nil {
		t.Fatalf("AddFact: %v", err)
	}
	if len(conflicts) != 1 || conflicts[0].Kind != "retroactive" {
		t.Fatalf("retroactive conflict not recorded: %+v", conflicts)
	}
	if old.ValidTo == nil || !old.ValidTo.Equal(past) {
		t.Fatalf("old fact not truncated at conflicting valid_from: %+v", old.ValidTo)
	}
	if got := svc.BatchGetAt([]string{"city"}, t0.Add(time.Hour)); got["city"].Value != "北京" {
		t.Fatalf("replay at past time wrong: %+v", got["city"])
	}
	got := svc.BatchGet([]string{"city"})
	if got["city"].Value != "上海" || got["city"].ID != nf.ID {
		t.Fatalf("current version wrong: %+v", got["city"])
	}
}

func TestPersistenceRoundTrip(t *testing.T) {
	dir := t.TempDir()
	mc := NewMockClock(t0)
	svc, err := NewService(mc, NewStore(dir))
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	mustAdd(t, svc, "city", "北京", t0)
	a, err := svc.NewAnswer("住哪？", []string{"city"})
	if err != nil {
		t.Fatalf("NewAnswer: %v", err)
	}
	mc.Advance(time.Hour)
	mustAdd(t, svc, "city", "上海", mc.Now())
	if _, err := svc.VerifyAnswer(a.ID); err != nil {
		t.Fatalf("VerifyAnswer: %v", err)
	}
	reloaded, err := NewService(mc, NewStore(dir))
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if got := reloaded.BatchGet([]string{"city"}); got["city"].Value != "上海" {
		t.Fatalf("reloaded current version wrong: %+v", got["city"])
	}
	ra, ok := reloaded.Answer(a.ID)
	if !ok || !ra.Expired || ra.Context[0].Value != "北京" {
		t.Fatalf("reloaded answer lost snapshot/expiry: %+v", ra)
	}
	if len(reloaded.Failures()) != 1 {
		t.Fatalf("reloaded failures missing: %+v", reloaded.Failures())
	}
	nf := mustAdd(t, reloaded, "city", "广州", mc.Now())
	if nf.ID == "fact-1" || nf.ID == "fact-2" {
		t.Fatalf("id sequence restarted after reload: %s", nf.ID)
	}
}
