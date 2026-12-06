package rendercheck

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func newTestEngine(t *testing.T) *Engine {
	t.Helper()
	engine, err := NewEngine(t.TempDir())
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	return engine
}

func mobileRun(t *testing.T, engine *Engine, caller string) RunOutcome {
	t.Helper()
	outcome, err := engine.CreateRun(CreateRunRequest{
		DeviceID: "mobile-1",
		Caller:   caller,
		Observations: []Observation{
			{ComponentID: "hero-banner"},
			{ComponentID: "product-grid"},
			{ComponentID: "footer"},
		},
	})
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}
	return outcome
}

func TestOfflineRunStaysPendingUntilSync(t *testing.T) {
	engine := newTestEngine(t)
	outcome := mobileRun(t, engine, "mobile-reporter")
	if outcome.Run.Status != RunPendingMerge {
		t.Fatalf("run status = %q, want %q", outcome.Run.Status, RunPendingMerge)
	}
	if outcome.Run.Number != 1 || outcome.Run.Caller != "mobile-reporter" {
		t.Fatalf("run metadata lost: %#v", outcome.Run)
	}
	if len(outcome.Results) != 0 {
		t.Fatalf("offline run produced %d results before sync", len(outcome.Results))
	}

	synced, err := engine.SyncDevice("mobile-1", DeviceActionRequest{Caller: "sync-operator"})
	if err != nil {
		t.Fatalf("SyncDevice: %v", err)
	}
	if len(synced.Runs) != 1 {
		t.Fatalf("synced runs = %d, want 1", len(synced.Runs))
	}
	run := synced.Runs[0]
	if run.Status != RunMerged {
		t.Fatalf("run status = %q, want merged", run.Status)
	}
	if run.Number != 1 || run.Caller != "mobile-reporter" {
		t.Fatalf("original run metadata was not retained: %#v", run)
	}
	if len(synced.Results) != 3 {
		t.Fatalf("merged results = %d, want 3", len(synced.Results))
	}
}

func TestConfigChangeRecalculatesOnlyAffectedComponents(t *testing.T) {
	engine := newTestEngine(t)
	mobileRun(t, engine, "mobile-reporter")
	if _, err := engine.SyncDevice("mobile-1", DeviceActionRequest{Caller: "operator"}); err != nil {
		t.Fatalf("SyncDevice: %v", err)
	}
	before := engine.State()

	change, err := engine.ChangeConfig(ConfigChangeRequest{
		Field:  "feature.dense_grid",
		Value:  json.RawMessage(`true`),
		Caller: "config-operator",
	})
	if err != nil {
		t.Fatalf("ChangeConfig: %v", err)
	}
	if len(change.Recalculation.Affected) != 1 || change.Recalculation.Affected[0] != "product-grid" {
		t.Fatalf("affected = %#v, want product-grid", change.Recalculation.Affected)
	}
	if len(change.Recalculation.Recalculated) != 1 || change.Results[0].ComponentID != "product-grid" {
		t.Fatalf("recalculated = %#v", change.Results)
	}
	after := engine.State()
	for _, component := range after.Components {
		want := 1
		if component.ID == "product-grid" {
			want = 2
		}
		if component.Revision != want {
			t.Fatalf("%s revision = %d, want %d", component.ID, component.Revision, want)
		}
	}
	for _, result := range after.Results {
		if result.ComponentID != "product-grid" && result.Revision != 1 {
			t.Fatalf("unaffected %s was recalculated: %#v", result.ComponentID, result)
		}
	}
	if len(before.Results) != len(after.Results) {
		t.Fatalf("result count changed unexpectedly")
	}
}

func TestManualConfirmationIsNeverOverwritten(t *testing.T) {
	engine := newTestEngine(t)
	mobileRun(t, engine, "mobile-reporter")
	if _, err := engine.SyncDevice("mobile-1", DeviceActionRequest{Caller: "operator"}); err != nil {
		t.Fatalf("SyncDevice: %v", err)
	}
	hero := resultFor(t, engine, "mobile-1", "hero-banner")
	confirmed, err := engine.ConfirmResult(hero.ID, ConfirmRequest{
		Caller:   "reviewer",
		Decision: "accepted",
		Note:     "known mobile variant",
	})
	if err != nil {
		t.Fatalf("ConfirmResult: %v", err)
	}
	if confirmed.Confirmed == nil || confirmed.Confirmed.Caller != "reviewer" {
		t.Fatalf("confirmation not stored: %#v", confirmed)
	}

	change, err := engine.ChangeConfig(ConfigChangeRequest{
		Field:  "font.size",
		Value:  json.RawMessage(`18`),
		Caller: "config-operator",
	})
	if err != nil {
		t.Fatalf("ChangeConfig: %v", err)
	}
	if !containsID(change.Recalculation.PreservedManual, hero.ID) {
		t.Fatalf("manual result was not preserved: %#v", change.Recalculation)
	}
	if resultFor(t, engine, "mobile-1", "footer").Revision != 2 {
		t.Fatalf("footer should have been recalculated")
	}

	// A later report from the same device is ignored for the locked result.
	outcome, err := engine.CreateRun(CreateRunRequest{
		DeviceID:     "mobile-1",
		Caller:       "late-reporter",
		Observations: []Observation{{ComponentID: "hero-banner"}},
	})
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}
	if !containsID(outcome.PreservedManual, hero.ID) {
		t.Fatalf("later report overwrote confirmation: %#v", outcome)
	}
	latest := resultFor(t, engine, "mobile-1", "hero-banner")
	if latest.Confirmed == nil || latest.Confirmed.Caller != "reviewer" {
		t.Fatalf("confirmation lost after later run: %#v", latest)
	}
}

func TestAnomalySnapshotContainsDeviceConfigScreenshotAndSource(t *testing.T) {
	engine := newTestEngine(t)
	mobileRun(t, engine, "mobile-reporter")
	if _, err := engine.SyncDevice("mobile-1", DeviceActionRequest{Caller: "operator"}); err != nil {
		t.Fatalf("SyncDevice: %v", err)
	}
	items, err := engine.Snapshots()
	if err != nil {
		t.Fatalf("Snapshots: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("snapshots = %d, want 3", len(items))
	}
	raw, err := engine.Snapshot(items[0].ID)
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	var snapshot Snapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	if snapshot.DeviceConfig.Viewport.Width != 390 || snapshot.ActualConfig.Viewport.Width != 390 {
		t.Fatalf("device config missing from snapshot: %#v", snapshot)
	}
	if snapshot.Source.Caller != "mobile-reporter" || snapshot.Source.RunNumber != 1 {
		t.Fatalf("source metadata missing: %#v", snapshot.Source)
	}
	if snapshot.IssueScreenshot.URL == "" || snapshot.IssueScreenshot.ContentType != "image/png" {
		t.Fatalf("issue screenshot missing: %#v", snapshot.IssueScreenshot)
	}
	if len(snapshot.Differences) == 0 {
		t.Fatalf("snapshot has no rendering differences")
	}
	path := filepath.Join(engine.store.snapDir, items[0].ID+".json")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("snapshot file missing: %v", err)
	}
}

func resultFor(t *testing.T, engine *Engine, deviceID, componentID string) Result {
	t.Helper()
	index := findResultIndex(&engine.state, deviceID, componentID)
	if index < 0 {
		t.Fatalf("no result for %s/%s", deviceID, componentID)
	}
	return engine.state.Results[index]
}
