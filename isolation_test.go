package main

import "testing"

func TestSeedMockProducesOppositeProjectPreferences(t *testing.T) {
	svc, _ := newTestService(t)
	alpha, err := svc.GetMemory("mem-alpha-indent")
	if err != nil {
		t.Fatal(err)
	}
	beta, err := svc.GetMemory("mem-beta-indent")
	if err != nil {
		t.Fatal(err)
	}
	if alpha.ProjectID != "proj-alpha" || alpha.Value != "2-spaces" {
		t.Fatalf("alpha preference = %+v", alpha)
	}
	if beta.ProjectID != "proj-beta" || beta.Value != "tabs" {
		t.Fatalf("beta preference = %+v", beta)
	}
	if alpha.Value == beta.Value {
		t.Fatalf("mock preferences should conflict, both %q", alpha.Value)
	}
}

func TestNewSessionDoesNotInheritOldProjectConclusions(t *testing.T) {
	svc, _ := newTestService(t)
	_, err := svc.CreateSession(testEditor(), CreateSessionRequest{
		ID: "sess-gamma-new", UserID: MockUserID, ProjectID: "proj-gamma", Purpose: "editor_style",
	})
	if err != nil {
		t.Fatal(err)
	}
	session, prefs, err := svc.SessionPreferences("sess-gamma-new")
	if err != nil {
		t.Fatal(err)
	}
	if session.ProjectID != "proj-gamma" || len(prefs) != 0 {
		t.Fatalf("new gamma session leaked preferences: session=%+v prefs=%+v", session, prefs)
	}

	_, err = svc.CreateSession(testEditor(), CreateSessionRequest{
		ID: "sess-alpha-old", UserID: MockUserID, ProjectID: "proj-alpha", Purpose: "editor_style",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, alphaPrefs, err := svc.SessionPreferences("sess-alpha-old")
	if err != nil {
		t.Fatal(err)
	}
	if len(alphaPrefs) != 1 || alphaPrefs[0].ID != "mem-alpha-indent" {
		t.Fatalf("alpha current preferences = %+v", alphaPrefs)
	}
}

func TestValidityWindowFiltersExpiredAndFutureCandidates(t *testing.T) {
	svc, _ := newTestService(t)
	active := svc.ListCandidates(CandidateFilter{
		UserID: MockUserID, ProjectID: "proj-alpha", Purpose: "editor_style",
	})
	if len(active) != 1 || active[0].ID != "cand-alpha-indent" {
		t.Fatalf("active alpha candidates = %+v", active)
	}
	includingExpired := svc.ListCandidates(CandidateFilter{
		UserID: MockUserID, ProjectID: "proj-alpha", Purpose: "editor_style", IncludeExpired: true,
	})
	if len(includingExpired) != 2 {
		t.Fatalf("including expired candidates count = %d, want 2", len(includingExpired))
	}
	gammaActive := svc.ListCandidates(CandidateFilter{
		UserID: MockUserID, ProjectID: "proj-gamma", Purpose: "editor_style",
	})
	if len(gammaActive) != 0 {
		t.Fatalf("future gamma candidate should be outside current window: %+v", gammaActive)
	}
	gammaAll := svc.ListCandidates(CandidateFilter{
		UserID: MockUserID, ProjectID: "proj-gamma", Purpose: "editor_style", IncludeExpired: true,
	})
	if len(gammaAll) != 1 || gammaAll[0].ID != "cand-gamma-future-indent" {
		t.Fatalf("gamma all candidates = %+v", gammaAll)
	}
}

func TestSourceBoardShowsConflictingSourcesSideBySide(t *testing.T) {
	svc, _ := newTestService(t)
	board, err := svc.BuildSourceBoard(testViewer(), "v2", SourceBoardFilter{
		UserID: MockUserID, Purpose: "editor_style",
	})
	if err != nil {
		t.Fatal(err)
	}
	if board.ConflictCount != 1 || !board.CrossProject {
		t.Fatalf("board conflictCount=%d crossProject=%v", board.ConflictCount, board.CrossProject)
	}
	var group *BoardGroup
	for i := range board.Groups {
		if board.Groups[i].Key == "indent_style" {
			group = &board.Groups[i]
		}
	}
	if group == nil || !group.Conflicting {
		t.Fatalf("indent group missing or not conflicting: %+v", board.Groups)
	}
	if len(group.Values) != 2 || group.Values[0] != "2-spaces" || group.Values[1] != "tabs" {
		t.Fatalf("conflict values = %v", group.Values)
	}
	if len(group.Sources) < 2 {
		t.Fatalf("expected at least two sources, got %+v", group.Sources)
	}
}
