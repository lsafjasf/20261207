package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testClock() time.Time {
	return time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
}

func testActor(userID, role string) Actor {
	return Actor{UserID: userID, Role: role, Permissions: permissionsForRole(role)}
}

func testAdmin() Actor    { return testActor(MockUserID, RoleAdmin) }
func testEditor() Actor   { return testActor(MockUserID, RoleEditor) }
func testViewer() Actor   { return testActor(MockUserID, RoleViewer) }
func testReviewer() Actor { return testActor(MockUserID, RoleReviewer) }

func newTestService(t *testing.T) (*Service, string) {
	t.Helper()
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	svc := NewService(store)
	svc.SetClock(testClock())
	added, err := svc.SeedMock(testAdmin())
	if err != nil {
		t.Fatalf("SeedMock: %v", err)
	}
	if added != 11 {
		t.Fatalf("SeedMock added = %d, want 11", added)
	}
	return svc, dir
}

func requireAPIErrorCode(t *testing.T, err error, code string) *APIError {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error code %q, got nil", code)
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T: %v", err, err)
	}
	if apiErr.Code != code {
		t.Fatalf("error code = %q, want %q (status %d, message %s)", apiErr.Code, code, apiErr.Status, apiErr.Message)
	}
	return apiErr
}

func readSnapshotFile(t *testing.T, dir string, record SnapshotRecord) SnapshotFile {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(record.Path)))
	if err != nil {
		t.Fatalf("read snapshot %s: %v", record.Path, err)
	}
	var file SnapshotFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("parse snapshot %s: %v", record.Path, err)
	}
	return file
}
