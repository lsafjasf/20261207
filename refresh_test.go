package main

import (
	"testing"
	"time"
)

func TestRefreshInvalidatesOnlyChangedItems(t *testing.T) {
	s := testStore(t)
	now := timeNow()
	q := sampleQuery()
	snap, _, err := s.lockSnapshot(lockRequest{QueryID: "q1", Query: q}, now)
	if err != nil {
		t.Fatal(err)
	}

	bad := goodConfig(q)
	bad.Title = "错误标题"
	bad.Unit = "元" // title + unit conflicts; legend/window untouched
	cand, conflicts, err := s.createCandidate(snap, bad, "manual", "tester", true, now)
	if err != nil {
		t.Fatal(err)
	}
	var titleID, unitID string
	for _, c := range conflicts {
		switch c.Item {
		case ItemTitle:
			titleID = c.ID
		case ItemUnit:
			unitID = c.ID
		}
	}
	if _, err := s.confirmConflict(titleID, confirmRequest{Caller: "u", Decision: StatusConfirmed}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.confirmConflict(unitID, confirmRequest{Caller: "u", Decision: StatusDisputed}, now); err != nil {
		t.Fatal(err)
	}

	// Refresh changes only the unit. Title/legend/time-window annotations survive.
	refreshed := q
	refreshed.Unit = "千元"
	report, err := s.refreshSnapshot(lockRequest{QueryID: "q1", Query: refreshed}, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.ChangedItems) != 1 || report.ChangedItems[0] != ItemUnit {
		t.Fatalf("changed items = %v, want [unit]", report.ChangedItems)
	}
	if len(report.InvalidatedConflictIDs) != 1 || report.InvalidatedConflictIDs[0] != unitID {
		t.Fatalf("invalidated = %v, want only %s", report.InvalidatedConflictIDs, unitID)
	}
	if len(report.PreservedConflictIDs) != 1 || report.PreservedConflictIDs[0] != titleID {
		t.Fatalf("preserved = %v, want %s", report.PreservedConflictIDs, titleID)
	}
	if got := s.candidateByID(cand.ID).Status; got != CandidateStale {
		t.Fatalf("candidate status = %s, want stale", got)
	}

	// New snapshot version exists; old one is retained for history.
	if len(s.state.Snapshots) != 2 || s.state.Snapshots[1].Version != 2 {
		t.Fatalf("snapshots = %d, want two retained versions", len(s.state.Snapshots))
	}

	// Invalidated conflict cannot be re-confirmed without re-checking.
	if _, err := s.confirmConflict(unitID, confirmRequest{Caller: "u", Decision: StatusConfirmed}, now); err == nil {
		t.Fatal("invalidated conflict must refuse confirmation")
	}
}

func TestRefreshResolvesConflictWhenItemReturnsToBaseline(t *testing.T) {
	s := testStore(t)
	now := timeNow()
	q := sampleQuery()
	snap, _, _ := s.lockSnapshot(lockRequest{QueryID: "q1", Query: q}, now)

	bad := goodConfig(q)
	bad.Title = "错误标题"
	_, conflicts, err := s.createCandidate(snap, bad, "manual", "tester", true, now)
	if err != nil {
		t.Fatal(err)
	}
	// Refresh changes the title to match the candidate: conflict no longer applies.
	refreshed := q
	refreshed.Title = "错误标题"
	report, err := s.refreshSnapshot(lockRequest{QueryID: "q1", Query: refreshed}, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.ResolvedConflictIDs) != 1 || report.ResolvedConflictIDs[0] != conflicts[0].ID {
		t.Fatalf("resolved = %v", report.ResolvedConflictIDs)
	}
}

func TestReplayKeepsHistoryAndVersions(t *testing.T) {
	s := testStore(t)
	now := timeNow()
	first, err := s.replayScenario("sales-dashboard", "tester", now)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Candidates) != 2 || len(first.Conflicts) == 0 {
		t.Fatalf("replay should create 2 candidates with conflicts: %+v", first)
	}
	// Replaying again must not erase prior snapshots/candidates.
	second, err := s.replayScenario("sales-dashboard", "tester", now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if second.Snapshots[0].ID != first.Snapshots[0].ID {
		t.Fatal("identical mock payload must reuse the locked snapshot")
	}
	if len(s.state.Candidates) != 4 {
		t.Fatalf("candidates = %d, want 4 retained across replays", len(s.state.Candidates))
	}
	if len(s.state.Replays) != 2 {
		t.Fatalf("replay runs = %d, want 2", len(s.state.Replays))
	}
	// Versions keep incrementing for the same query.
	if second.Candidates[0].Version != 3 {
		t.Fatalf("version after second replay = %d, want 3", second.Candidates[0].Version)
	}
	// State survives a reload from disk.
	reloaded, err := NewStore(s.path, s.dropDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.state.Snapshots) != len(s.state.Snapshots) ||
		len(reloaded.state.Conflicts) != len(s.state.Conflicts) {
		t.Fatal("reloaded state lost history")
	}
}

func TestDisputedConflictBlocksDelivery(t *testing.T) {
	s := testStore(t)
	now := timeNow()
	q := sampleQuery()
	snap, _, _ := s.lockSnapshot(lockRequest{QueryID: "q1", Query: q}, now)
	bad := goodConfig(q)
	bad.Unit = "元"
	cand, conflicts, _ := s.createCandidate(snap, bad, "manual", "tester", true, now)
	if _, err := s.confirmConflict(conflicts[0].ID,
		confirmRequest{Caller: "u", Decision: StatusDisputed, Note: "口径待讨论"}, now); err != nil {
		t.Fatal(err)
	}
	report, err := s.validateCandidate(cand.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if report.Valid || len(report.Disputed) != 1 {
		t.Fatalf("disputed item must block delivery: %+v", report)
	}
}
