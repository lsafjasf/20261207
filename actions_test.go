package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMergeRejectAndPermissionScopedSnapshots(t *testing.T) {
	svc, dir := newTestService(t)

	if _, err := svc.MergeCandidate(testViewer(), "v2", "cand-alpha-indent", DecisionRequest{}); err == nil {
		t.Fatal("viewer merge should be forbidden")
	} else {
		requireAPIErrorCode(t, err, "permission_denied")
	}

	candidate, err := svc.CreateCandidate(testEditor(), CreateCandidateRequest{
		ProjectID: "proj-gamma", Purpose: "editor_style", Key: "line_ending", Value: "lf",
		Title: "Gamma LF endings", Source: &Source{
			Kind: "local_mock", Label: "Gamma secret source", Reference: "secret-reference-123",
			Excerpt: "secret excerpt must be redacted for viewer", Confidence: 0.91,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	mergeResult, err := svc.MergeCandidate(testEditor(), "v2", candidate.ID, DecisionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if mergeResult.Memory == nil || mergeResult.Memory.Value != "lf" || mergeResult.Snapshot.Kind != SnapshotKindMerge {
		t.Fatalf("unexpected merge result: %+v", mergeResult)
	}
	mergeSnapshot := readSnapshotFile(t, dir, mergeResult.Snapshot)
	if !mergeSnapshot.Principal.Can(PermissionSourceDetail) || mergeSnapshot.Redacted {
		t.Fatalf("editor merge snapshot should be full and unredacted: %+v", mergeSnapshot.Principal)
	}
	mergeRaw, _ := json.Marshal(mergeSnapshot)
	if !strings.Contains(string(mergeRaw), "secret-reference-123") {
		t.Fatal("editor snapshot should retain source reference")
	}

	viewerRef, err := svc.CreateReferenceSnapshot(testViewer(), "v1", ReferenceSnapshotRequest{
		ProjectID: "proj-gamma", Purpose: "editor_style", MemoryIDs: []string{mergeResult.Memory.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	viewerFile := readSnapshotFile(t, dir, viewerRef.Snapshot)
	if !viewerFile.Redacted {
		t.Fatal("viewer reference snapshot must be marked redacted")
	}
	viewerRaw, _ := json.Marshal(viewerFile)
	text := string(viewerRaw)
	if strings.Contains(text, "secret-reference-123") || strings.Contains(text, "secret excerpt") {
		t.Fatalf("viewer snapshot leaked detailed source fields: %s", text)
	}
	if !strings.Contains(text, "Gamma secret source") {
		t.Fatal("viewer snapshot should retain public source label")
	}

	editorRef, err := svc.CreateReferenceSnapshot(testEditor(), "v2", ReferenceSnapshotRequest{
		ProjectID: "proj-gamma", Purpose: "editor_style", MemoryIDs: []string{mergeResult.Memory.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	editorFile := readSnapshotFile(t, dir, editorRef.Snapshot)
	editorRaw, _ := json.Marshal(editorFile)
	if !strings.Contains(string(editorRaw), "secret-reference-123") {
		t.Fatal("editor reference snapshot should retain detailed source")
	}

	rejectCandidate, err := svc.CreateCandidate(testEditor(), CreateCandidateRequest{
		ProjectID: "proj-gamma", Purpose: "editor_style", Key: "quote_style", Value: "single",
	})
	if err != nil {
		t.Fatal(err)
	}
	rejectResult, err := svc.RejectCandidate(testEditor(), "v2", rejectCandidate.ID, DecisionRequest{Reason: "Gamma requires double quotes"})
	if err != nil {
		t.Fatal(err)
	}
	if rejectResult.Candidate.Status != StatusCandidateRejected || rejectResult.Candidate.RejectionReason != "Gamma requires double quotes" {
		t.Fatalf("reject result = %+v", rejectResult.Candidate)
	}
	rejectFile := readSnapshotFile(t, dir, rejectResult.Snapshot)
	if rejectFile.Kind != SnapshotKindReject || len(rejectFile.Items) != 1 {
		t.Fatalf("reject snapshot = %+v", rejectFile)
	}

	conflicting, err := svc.CreateCandidate(testEditor(), CreateCandidateRequest{
		ProjectID: "proj-gamma", Purpose: "editor_style", Key: "line_ending", Value: "crlf",
	})
	if err != nil {
		t.Fatal(err)
	}
	secondMerge, err := svc.MergeCandidate(testEditor(), "v2", conflicting.ID, DecisionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if secondMerge.Memory.Version != 2 || secondMerge.Memory.PreviousMemoryID != "" {
		t.Fatalf("new memory should be version 2: %+v", secondMerge.Memory)
	}
	first, err := svc.GetMemory(mergeResult.Memory.ID)
	if err != nil {
		t.Fatal(err)
	}
	if first.Status != StatusMemorySuperseded || first.SupersededByMemoryID != secondMerge.Memory.ID {
		t.Fatalf("old memory should be superseded: %+v", first)
	}
	_, prefs, err := svc.SessionPreferences(mustCreateSession(t, svc, "sess-gamma-actions", "proj-gamma"))
	if err != nil {
		t.Fatal(err)
	}
	if len(prefs) != 1 || prefs[0].Value != "crlf" {
		t.Fatalf("session should use latest merged value only: %+v", prefs)
	}
}

func mustCreateSession(t *testing.T, svc *Service, id, projectID string) string {
	t.Helper()
	_, err := svc.CreateSession(testEditor(), CreateSessionRequest{ID: id, UserID: MockUserID, ProjectID: projectID, Purpose: "editor_style"})
	if err != nil {
		t.Fatalf("create session %s: %v", id, err)
	}
	return id
}

func TestStateAndSnapshotsReloadAfterRestart(t *testing.T) {
	svc, dir := newTestService(t)
	candidate, err := svc.CreateCandidate(testEditor(), CreateCandidateRequest{
		ProjectID: "proj-gamma", Purpose: "editor_style", Key: "restart_key", Value: "restart-value",
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := svc.MergeCandidate(testEditor(), "v1", candidate.ID, DecisionRequest{})
	if err != nil {
		t.Fatal(err)
	}

	reloadedStore, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	reloaded := NewService(reloadedStore)
	memory, err := reloaded.GetMemory(result.Memory.ID)
	if err != nil {
		t.Fatalf("memory not reloaded: %v", err)
	}
	if memory.Value != "restart-value" {
		t.Fatalf("reloaded memory = %+v", memory)
	}
	record, file, err := reloaded.GetSnapshot(result.Snapshot.ID)
	if err != nil {
		t.Fatalf("snapshot not reloaded: %v", err)
	}
	if record.Path != result.Snapshot.Path || file.SnapshotID != result.Snapshot.ID {
		t.Fatalf("snapshot mismatch record=%+v file=%+v", record, file)
	}
}
