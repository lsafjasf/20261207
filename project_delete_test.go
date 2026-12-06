package main

import "testing"

func TestProjectDeletionCascadesAndRecordsFailureReasons(t *testing.T) {
	svc, _ := newTestService(t)
	mustCreateSession(t, svc, "sess-alpha-delete", "proj-alpha")
	mustCreateSession(t, svc, "sess-gamma-delete", "proj-gamma")

	betaAuth, err := svc.CreateCrossProjectAuthorization(testAdmin(), "v2", CreateAuthorizationRequest{
		SourceProjectID: "proj-beta", TargetProjectID: "proj-gamma", Purpose: "editor_style",
		MemoryID: "mem-beta-indent", ConsentText: "Explicit authorization to borrow Beta tabs into Gamma.", Confirmed: true,
		TTLHours: 24,
	})
	if err != nil {
		t.Fatal(err)
	}
	borrow, err := svc.BorrowPreferences(testEditor(), "v2", BorrowRequest{AuthorizationID: betaAuth.Authorization.ID})
	if err != nil {
		t.Fatal(err)
	}
	borrowedBetaID := borrow.Memories[0].ID

	deleteAlpha, err := svc.DeleteProject(testAdmin(), "proj-alpha", DeleteProjectRequest{Reason: "Alpha archived"})
	if err != nil {
		t.Fatal(err)
	}
	if deleteAlpha.InvalidatedCandidates != 2 {
		t.Fatalf("alpha invalidated candidates = %d, want 2", deleteAlpha.InvalidatedCandidates)
	}
	if deleteAlpha.InvalidatedMemories != 2 {
		t.Fatalf("alpha invalidated memories = %d, want 2", deleteAlpha.InvalidatedMemories)
	}
	if len(deleteAlpha.Failures) != 4 {
		t.Fatalf("alpha failure records = %d, want 4", len(deleteAlpha.Failures))
	}
	project, err := svc.GetProject("proj-alpha")
	if err != nil {
		t.Fatal(err)
	}
	if project.Status != StatusProjectDeleted || project.DeleteReason != "Alpha archived" || project.DeletedAt == nil {
		t.Fatalf("deleted project = %+v", project)
	}
	alphaCandidate, err := svc.GetCandidate("cand-alpha-indent")
	if err != nil {
		t.Fatal(err)
	}
	if alphaCandidate.Status != StatusCandidateInvalid || alphaCandidate.PreviousStatus != StatusCandidateMerged || alphaCandidate.InvalidReason != ReasonProjectDeleted {
		t.Fatalf("alpha candidate cascade = %+v", alphaCandidate)
	}
	alphaMemory, err := svc.GetMemory("mem-alpha-indent")
	if err != nil {
		t.Fatal(err)
	}
	if alphaMemory.Status != StatusMemoryInvalid || alphaMemory.InvalidReason != ReasonProjectDeleted {
		t.Fatalf("alpha memory cascade = %+v", alphaMemory)
	}
	if failures := svc.ListFailures(testAdmin(), "proj-alpha", ReasonProjectDeleted); len(failures) != 4 {
		t.Fatalf("persisted alpha deletion failures = %d, want 4", len(failures))
	}
	if _, _, err := svc.SessionPreferences("sess-alpha-delete"); err == nil {
		t.Fatal("deleted project session preferences should fail")
	} else {
		requireAPIErrorCode(t, err, ReasonProjectDeleted)
	}
	if _, err := svc.CreateSession(testEditor(), CreateSessionRequest{ProjectID: "proj-alpha", Purpose: "editor_style"}); err == nil {
		t.Fatal("new session for deleted project should fail")
	} else {
		requireAPIErrorCode(t, err, ReasonProjectDeleted)
	}
	if _, err := svc.CreateCandidate(testEditor(), CreateCandidateRequest{ProjectID: "proj-alpha", Purpose: "editor_style", Key: "x", Value: "y"}); err == nil {
		t.Fatal("candidate creation in deleted project should fail")
	} else {
		requireAPIErrorCode(t, err, ReasonProjectDeleted)
	}
	if _, err := svc.DeleteProject(testAdmin(), "proj-alpha", DeleteProjectRequest{}); err == nil {
		t.Fatal("second deletion should conflict")
	} else {
		requireAPIErrorCode(t, err, ReasonProjectDeleted)
	}

	deleteBeta, err := svc.DeleteProject(testAdmin(), "proj-beta", DeleteProjectRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if deleteBeta.InvalidatedCandidates != 2 {
		t.Fatalf("beta invalidated candidates = %d, want 2", deleteBeta.InvalidatedCandidates)
	}
	if deleteBeta.InvalidatedMemories != 2 {
		t.Fatalf("beta invalidated memories (direct + borrowed) = %d, want 2", deleteBeta.InvalidatedMemories)
	}
	if deleteBeta.RevokedAuthorizations != 1 {
		t.Fatalf("beta revoked authorizations = %d, want 1", deleteBeta.RevokedAuthorizations)
	}
	borrowed, err := svc.GetMemory(borrowedBetaID)
	if err != nil {
		t.Fatal(err)
	}
	if borrowed.Status != StatusMemoryInvalid || borrowed.InvalidReason != ReasonOriginProjectDeleted {
		t.Fatalf("borrowed copy after origin deletion = %+v", borrowed)
	}
	_, gammaPrefs, err := svc.SessionPreferences("sess-gamma-delete")
	if err != nil {
		t.Fatal(err)
	}
	if len(gammaPrefs) != 0 {
		t.Fatalf("gamma session must not retain deleted origin preference: %+v", gammaPrefs)
	}
	gamma, err := svc.GetProject("proj-gamma")
	if err != nil || gamma.Status != StatusProjectActive {
		t.Fatalf("gamma should remain active: project=%+v err=%v", gamma, err)
	}
}
