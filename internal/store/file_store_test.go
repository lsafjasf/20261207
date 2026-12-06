package store_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"memoryreview/internal/domain"
	"memoryreview/internal/store"
)

func TestLoadMissingFilesReturnsFreshState(t *testing.T) {
	fileStore := store.New(t.TempDir())
	state, archives, err := fileStore.Load()
	if err != nil {
		t.Fatalf("load fresh store: %v", err)
	}
	if state.SchemaVersion != domain.SchemaVersion || state.NextSequence != 1 {
		t.Fatalf("fresh state not initialized: %+v", state)
	}
	if len(state.Candidates) != 0 || len(archives) != 0 {
		t.Fatalf("fresh store is not empty: %+v %+v", state, archives)
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	fileStore := store.New(dir)
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	state := domain.NewState()
	state.NextSequence = 10
	state.Candidates["cand-000001"] = &domain.Candidate{
		ID:          "cand-000001",
		UserID:      "user-1",
		MemoryKey:   "theme",
		Content:     "Prefers dark mode",
		Source:      domain.SourceRef{Kind: "chat", Ref: "m1"},
		Purpose:     "personalization",
		Sensitivity: domain.SensitivityLow,
		Queue:       domain.QueueLow,
		Status:      domain.CandidatePending,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	memory := &domain.Memory{
		UserID:    "user-1",
		MemoryKey: "theme",
		Content:   "Prefers light mode",
		Version:   1,
		Review: domain.ReviewRecord{
			ID:          "review-000002",
			CandidateID: "cand-000001",
			ReviewerID:  "old-reviewer",
			Decision:    domain.DecisionApprove,
			Comment:     "old comment",
			ExpiresAt:   now.Add(24 * time.Hour),
		},
		ExpiresAt: now.Add(24 * time.Hour),
		UpdatedAt: now,
	}
	archives := []domain.ArchiveRecord{{
		ID:                    "arc-000003",
		RecordType:            "memory_version",
		CandidateID:           "cand-000001",
		UserID:                "user-1",
		MemoryKey:             "theme",
		Version:               1,
		Reason:                "replaced",
		ReviewComment:         "old comment",
		ExpiresAt:             now.Add(24 * time.Hour),
		PreviousReviewComment: "old comment",
		PreviousExpiresAt:     now.Add(24 * time.Hour),
		Memory:                memory,
		At:                    now,
	}}
	if err := fileStore.Save(state, archives); err != nil {
		t.Fatalf("save state: %v", err)
	}

	loadedState, loadedArchives, err := fileStore.Load()
	if err != nil {
		t.Fatalf("load state: %v", err)
	}
	if loadedState.NextSequence != 10 || len(loadedState.Candidates) != 1 {
		t.Fatalf("state did not round-trip: %+v", loadedState)
	}
	if len(loadedArchives) != 1 || loadedArchives[0].Memory == nil ||
		loadedArchives[0].Memory.Review.Comment != "old comment" {
		t.Fatalf("archive did not round-trip: %+v", loadedArchives)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read data dir: %v", err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp-") {
			t.Fatalf("temporary file was not cleaned up: %s", entry.Name())
		}
	}
}

func TestCorruptOrUnsupportedStateIsRejected(t *testing.T) {
	dir := t.TempDir()
	fileStore := store.New(dir)
	statePath, _ := fileStore.Paths()
	if err := os.MkdirAll(filepath.Dir(statePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, []byte(`{"schema_version": 9}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := fileStore.Load(); err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("unsupported schema should fail, got %v", err)
	}
	if err := os.WriteFile(statePath, []byte(`{`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := fileStore.Load(); err == nil {
		t.Fatal("corrupt state should fail to load")
	}
}
