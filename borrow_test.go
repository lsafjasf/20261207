package main

import (
	"testing"
	"time"
)

func TestCrossProjectBorrowRequiresSeparateAuthorization(t *testing.T) {
	svc, _ := newTestService(t)
	mustCreateSession(t, svc, "sess-gamma-borrow", "proj-gamma")

	_, err := svc.BorrowPreferences(testEditor(), "v2", BorrowRequest{AuthorizationID: "auth-missing"})
	requireAPIErrorCode(t, err, ReasonMissingAuthorization)
	if failures := svc.ListFailures(testAdmin(), "", ReasonMissingAuthorization); len(failures) != 1 {
		t.Fatalf("missing authorization failures = %d, want 1", len(failures))
	}

	_, err = svc.CreateCrossProjectAuthorization(testViewer(), "v2", CreateAuthorizationRequest{
		SourceProjectID: "proj-alpha", TargetProjectID: "proj-gamma", Purpose: "editor_style",
		MemoryID: "mem-alpha-indent", ConsentText: "I explicitly authorize borrowing Alpha indentation into Gamma.", Confirmed: true,
	})
	requireAPIErrorCode(t, err, "permission_denied")

	authResult, err := svc.CreateCrossProjectAuthorization(testAdmin(), "v2", CreateAuthorizationRequest{
		SourceProjectID: "proj-alpha", TargetProjectID: "proj-gamma", Purpose: "editor_style",
		MemoryID: "mem-alpha-indent", ConsentText: "I explicitly authorize borrowing Alpha indentation into Gamma.", Confirmed: true,
		TTLHours: 24,
	})
	if err != nil {
		t.Fatal(err)
	}
	if authResult.Authorization.Status != StatusAuthorizationActive || authResult.Snapshot.Kind != SnapshotKindAuthorization {
		t.Fatalf("authorization result = %+v", authResult)
	}

	borrow, err := svc.BorrowPreferences(testEditor(), "v2", BorrowRequest{AuthorizationID: authResult.Authorization.ID})
	if err != nil {
		t.Fatal(err)
	}
	if borrow.Created != 1 || len(borrow.Memories) != 1 {
		t.Fatalf("borrow result = %+v", borrow)
	}
	borrowed := borrow.Memories[0]
	if borrowed.ProjectID != "proj-gamma" || borrowed.OriginProjectID != "proj-alpha" || borrowed.Value != "2-spaces" {
		t.Fatalf("borrowed memory wrong scope/provenance: %+v", borrowed)
	}
	if borrowed.BorrowAuthorizationID != authResult.Authorization.ID || borrowed.Source.Kind != "cross_project_borrow" {
		t.Fatalf("borrowed source/grant missing: %+v", borrowed)
	}

	_, prefs, err := svc.SessionPreferences("sess-gamma-borrow")
	if err != nil {
		t.Fatal(err)
	}
	if len(prefs) != 1 || prefs[0].ID != borrowed.ID {
		t.Fatalf("gamma session should see authorized borrowed preference: %+v", prefs)
	}

	second, err := svc.BorrowPreferences(testEditor(), "v2", BorrowRequest{AuthorizationID: authResult.Authorization.ID})
	if err != nil {
		t.Fatal(err)
	}
	if second.Created != 0 || len(second.Memories) != 1 || second.Memories[0].ID != borrowed.ID {
		t.Fatalf("borrow should be idempotent: %+v", second)
	}

	revoked, err := svc.RevokeAuthorization(testAdmin(), authResult.Authorization.ID, "test revoke", "v2")
	if err != nil {
		t.Fatal(err)
	}
	if revoked.Authorization.Status != StatusAuthorizationRevoked {
		t.Fatalf("authorization = %+v", revoked.Authorization)
	}
	invalid, err := svc.GetMemory(borrowed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if invalid.Status != StatusMemoryInvalid || invalid.InvalidReason != ReasonBorrowGrantRevoked {
		t.Fatalf("borrowed memory after revoke = %+v", invalid)
	}
	_, prefsAfterRevoke, err := svc.SessionPreferences("sess-gamma-borrow")
	if err != nil {
		t.Fatal(err)
	}
	if len(prefsAfterRevoke) != 0 {
		t.Fatalf("revoked borrow must not remain in session: %+v", prefsAfterRevoke)
	}
}

func TestExpiredAuthorizationCannotBorrow(t *testing.T) {
	svc, _ := newTestService(t)
	authResult, err := svc.CreateCrossProjectAuthorization(testAdmin(), "v2", CreateAuthorizationRequest{
		SourceProjectID: "proj-alpha", TargetProjectID: "proj-gamma", Purpose: "editor_style",
		MemoryID: "mem-alpha-indent", ConsentText: "Explicit short-lived cross-project borrowing consent.", Confirmed: true,
		TTLHours: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	svc.SetClock(testClock().Add(2 * time.Hour))
	_, err = svc.BorrowPreferences(testEditor(), "v2", BorrowRequest{AuthorizationID: authResult.Authorization.ID})
	requireAPIErrorCode(t, err, ReasonAuthorizationInactive)
}
