package engine_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lsafjasf/20261207/internal/engine"
	"github.com/lsafjasf/20261207/internal/mock"
	"github.com/lsafjasf/20261207/internal/model"
	"github.com/lsafjasf/20261207/internal/store"
)

type testClock struct{ t time.Time }

func (c *testClock) Now() time.Time          { return c.t }
func (c *testClock) Advance(d time.Duration) { c.t = c.t.Add(d) }

func newTestEngine(t *testing.T) (*engine.Engine, *mock.Source, *testClock) {
	t.Helper()
	clk := &testClock{t: time.Date(2026, 12, 7, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))}
	src := mock.New()
	eng, err := engine.New(t.TempDir(), src, clk.Now)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	return eng, src, clk
}

func decisions(rep *model.ReconcileReport) map[string]string {
	out := map[string]string{}
	for _, e := range rep.Entries {
		out[e.ObjectID] = e.Decision
	}
	return out
}

func TestCorrectionScenarioArc(t *testing.T) {
	eng, src, clk := newTestEngine(t)

	seed, err := eng.SeedMockScenario()
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	if seed.Nodes != 9 || seed.Edges != 11 {
		t.Fatalf("seed graph = %d nodes %d edges", seed.Nodes, seed.Edges)
	}

	src.SetFault(engine.NodeRecVideos, true, "video upstream 503")
	clk.Advance(2 * time.Hour)

	rep, err := eng.CorrectPreference(engine.CorrectRequest{
		UserID: engine.UserID, Key: engine.PreferenceKey,
		NewValue: engine.NewTopic, Reason: "test correction", Operator: "tester",
	})
	if err != nil {
		t.Fatalf("CorrectPreference: %v", err)
	}
	if rep.TotalAffected != 9 {
		t.Fatalf("affected = %d, want 9", rep.TotalAffected)
	}
	dec := decisions(rep)
	wantDecisions := map[string]string{
		engine.RootPreferenceID:  model.DecisionUpdated,
		engine.NodeSummaryWeekly: model.DecisionSkippedLocked,
		engine.NodeRecArticles:   model.DecisionUpdated,
		engine.NodeRecVideos:     model.DecisionPending,
		engine.NodeCacheArticles: model.DecisionUpdated,
		engine.NodeCacheSummary:  model.DecisionUnchanged,
		engine.NodeDigestW48:     model.DecisionRetainedHistory,
		engine.NodeDeliveryW48:   model.DecisionRetainedHistory,
	}
	for id, want := range wantDecisions {
		if dec[id] != want {
			t.Errorf("decision[%s] = %q, want %q", id, dec[id], want)
		}
	}

	var summaryLock *model.LeaseCheck
	var cacheArtLock *model.LeaseCheck
	for i := range rep.LeaseChecks {
		switch rep.LeaseChecks[i].ObjectID {
		case engine.NodeSummaryWeekly:
			summaryLock = &rep.LeaseChecks[i]
		case engine.NodeCacheArticles:
			cacheArtLock = &rep.LeaseChecks[i]
		}
	}
	if summaryLock == nil || !summaryLock.Active || summaryLock.Owner != "review-bot" {
		t.Fatalf("summary lease not active: %+v", summaryLock)
	}
	if cacheArtLock == nil || cacheArtLock.Active || cacheArtLock.Status != model.LockStatusExpired {
		t.Fatalf("cache-articles lease should be expired: %+v", cacheArtLock)
	}

	var summaryContent, videosContent, digestContent string
	eng.Store().View(func(st *store.State) error {
		summaryContent = st.Objects[engine.NodeSummaryWeekly].Content
		videosContent = st.Objects[engine.NodeRecVideos].Content
		digestContent = st.Objects[engine.NodeDigestW48].Content
		if st.Pending[0].Attempts != 1 || len(st.Pending[0].Executions) != 1 || st.Pending[0].Executions[0].OK {
			t.Errorf("pending execution not retained: %+v", st.Pending[0])
		}
		if st.Corrections[0].OldValue != "golang" || st.Corrections[0].ToVersion != 2 {
			t.Errorf("correction record wrong: %+v", st.Corrections[0])
		}
		return nil
	})
	if !strings.Contains(summaryContent, "golang") || strings.Contains(summaryContent, "rust") {
		t.Fatalf("locked summary must keep old value, got: %s", summaryContent)
	}
	if !strings.Contains(videosContent, "golang") {
		t.Fatalf("failed item must retain last good old content, got: %s", videosContent)
	}
	if !strings.Contains(digestContent, "golang") || strings.Contains(digestContent, "rust") {
		t.Fatalf("sent digest must stay frozen on old preference")
	}

	// Heal mock and retry: execution history is retained and cache cascades.
	src.SetFault(engine.NodeRecVideos, false, "")
	retry, err := eng.RetryPending(engine.NodeRecVideos)
	if err != nil {
		t.Fatalf("RetryPending: %v", err)
	}
	if !retry.OK || retry.Item.Attempts != 2 || len(retry.Item.Executions) != 2 {
		t.Fatalf("retry result wrong: %+v", retry)
	}
	foundCascade := false
	for _, id := range retry.UpdatedObjects {
		if id == engine.NodeCacheVideos {
			foundCascade = true
		}
	}
	if !foundCascade {
		t.Fatalf("video cache not cascaded: %v", retry.UpdatedObjects)
	}

	// JSON persistence round-trip through a fresh store handle.
	reloaded, err := store.Open(eng.Store().Dir())
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	reloaded.View(func(st *store.State) error {
		if len(st.Corrections) != 1 || len(st.Rollbacks) != 1 || len(st.Locks) != 2 {
			t.Errorf("records not persisted: corr=%d rb=%d locks=%d",
				len(st.Corrections), len(st.Rollbacks), len(st.Locks))
		}
		if len(st.Pending) != 1 || st.Pending[0].Status != model.PendingStatusResolved ||
			len(st.Pending[0].Executions) != 2 {
			t.Errorf("pending history not persisted: %+v", st.Pending)
		}
		if st.Objects[engine.NodeRecVideos].Content == "" ||
			!strings.Contains(st.Objects[engine.NodeRecVideos].Content, "rust") {
			t.Errorf("retried video content not persisted as new value")
		}
		return nil
	})

	// Rollback restores old values; the rollback record itself keeps them.
	var rbID string
	eng.Store().View(func(st *store.State) error {
		rbID = st.Corrections[0].RollbackPointID
		return nil
	})
	rb, err := eng.Rollback(rbID)
	if err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if rb.PreferenceValue != "golang" || rb.PreferenceVersion != 1 || len(rb.RestoredObjects) != 9 {
		t.Fatalf("rollback result wrong: %+v", rb)
	}
	eng.Store().View(func(st *store.State) error {
		if strings.Contains(st.Objects[engine.NodeRecArticles].Content, "rust") {
			t.Errorf("articles should be restored to golang after rollback")
		}
		if !strings.Contains(st.Rollbacks[0].PreferenceValue, "golang") || st.Rollbacks[0].ExecutedAt == nil {
			t.Errorf("rollback point should retain old value and execution time")
		}
		return nil
	})
}

func TestLockLifecycleConflictAndRelease(t *testing.T) {
	eng, _, _ := newTestEngine(t)
	if _, err := eng.SeedMockScenario(); err != nil {
		t.Fatalf("seed: %v", err)
	}
	lock, err := eng.AcquireLock(engine.AcquireLockRequest{
		ObjectID: engine.NodeRecArticles, Owner: "tester", Reason: "review",
		TTLSeconds: 3600,
	})
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	if lock.LockedContentVersion != 1 || !strings.Contains(lock.LockedContent, "golang") {
		t.Fatalf("lock should snapshot old content: %+v", lock)
	}
	if _, err := eng.AcquireLock(engine.AcquireLockRequest{ObjectID: engine.NodeRecArticles}); !errors.Is(err, engine.ErrConflict) {
		t.Fatalf("second active lease should conflict, got %v", err)
	}
	if _, err := eng.ReleaseLock(lock.ID, "tester"); err != nil {
		t.Fatalf("release: %v", err)
	}
	if _, err := eng.AcquireLock(engine.AcquireLockRequest{ObjectID: engine.NodeRecArticles}); err != nil {
		t.Fatalf("re-acquire after release should succeed: %v", err)
	}
}

func TestCorrectValidation(t *testing.T) {
	eng, _, _ := newTestEngine(t)
	if _, err := eng.CorrectPreference(engine.CorrectRequest{Key: engine.PreferenceKey, NewValue: "rust"}); !errors.Is(err, engine.ErrNotFound) {
		t.Fatalf("unseeded correction should be NotFound, got %v", err)
	}
	if _, err := eng.SeedMockScenario(); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := eng.CorrectPreference(engine.CorrectRequest{Key: engine.PreferenceKey, NewValue: "golang"}); !errors.Is(err, engine.ErrConflict) {
		t.Fatalf("same value should conflict, got %v", err)
	}
	if _, err := eng.CorrectPreference(engine.CorrectRequest{Key: engine.PreferenceKey, NewValue: "  "}); !errors.Is(err, engine.ErrInvalid) {
		t.Fatalf("empty value should be Invalid, got %v", err)
	}
}
