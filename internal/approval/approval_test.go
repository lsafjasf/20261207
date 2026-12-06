package approval

import (
	"os"
	"testing"
	"time"

	"sdkdep/internal/store"
)

func TestDecideRetainsPreviousValuesAndSnapshots(t *testing.T) {
	state := store.NewStateStore(t.TempDir(), t.TempDir())
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	state.Clock = func() time.Time { return now }
	service := &Service{State: state}

	expiry := now.Add(30 * 24 * time.Hour)
	if _, _, err := service.Request("svc-a", "io/ioutil", "initial reason", expiry); err != nil {
		t.Fatalf("request: %v", err)
	}

	approved, snapshot, err := service.Decide("svc-a", "io/ioutil", "approved", "second reason", expiry)
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	if approved.Status != "approved" {
		t.Fatalf("status = %s", approved.Status)
	}
	if len(approved.History) != 1 {
		t.Fatalf("expected one retained revision, got %d", len(approved.History))
	}
	previous := approved.History[0]
	if previous.Status != "requested" || previous.Reason != "initial reason" {
		t.Fatalf("old values not retained: %+v", previous)
	}
	if _, err := os.Stat(snapshot); err != nil {
		t.Fatalf("snapshot file missing: %v", err)
	}

	revoked, _, err := service.Decide("svc-a", "io/ioutil", "revoked", "third reason", expiry)
	if err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if len(revoked.History) != 2 || revoked.History[1].Status != "approved" {
		t.Fatalf("history must keep every old value: %+v", revoked.History)
	}
}
