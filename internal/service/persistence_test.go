package service_test

import (
	"testing"
	"time"

	"memoryreview/internal/domain"
	"memoryreview/internal/service"
)

func TestReviewStateAndArchiveSurviveRestart(t *testing.T) {
	dir := t.TempDir()
	svc, err := service.New(dir, service.WithClock(fixedClock))
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	item := mustSubmit(t, svc, candidate("theme", "Prefers dark mode"))
	mustApprove(t, svc, item.ID, "reviewer", "approved", testNow.Add(72*time.Hour))

	reloaded, err := service.New(dir, service.WithClock(fixedClock))
	if err != nil {
		t.Fatalf("reload service: %v", err)
	}
	memory, err := reloaded.Memory("user-1", "theme")
	if err != nil {
		t.Fatalf("reload memory: %v", err)
	}
	if memory.Version != 1 || memory.Review.ReviewerID != "reviewer" {
		t.Fatalf("memory did not survive restart: %+v", memory)
	}
	if records := reloaded.ReviewRecords(); len(records) != 1 {
		t.Fatalf("review records did not survive restart: %+v", records)
	}
	archives := reloaded.ArchiveRecords()
	if len(archives) == 0 || archives[len(archives)-1].RecordType != "review_decision" {
		t.Fatalf("archive did not survive restart: %+v", archives)
	}
	next := mustSubmit(t, reloaded, candidate("theme", "Prefers compact spacing"))
	if next.ID == item.ID {
		t.Fatalf("sequence restarted after reload: %s", next.ID)
	}
}

func TestMockProviderCursorAndSensitivityRouting(t *testing.T) {
	svc := newService(t)
	if entries := svc.MockPreferences(); len(entries) != 2 {
		t.Fatalf("unexpected built-in mock size: %d", len(entries))
	}

	first, err := svc.IngestMock("", nil)
	if err != nil {
		t.Fatalf("ingest first mock: %v", err)
	}
	if !first.Ambiguous || first.Source.Kind != "chat" || first.Purpose == "" {
		t.Fatalf("first fuzzy preference lost metadata: %+v", first)
	}
	if first.Queue != domain.QueueMedium || first.Sensitivity != domain.SensitivityMedium {
		t.Fatalf("first mock routed incorrectly: %+v", first)
	}

	second, err := svc.IngestMock("user-override", nil)
	if err != nil {
		t.Fatalf("ingest second mock: %v", err)
	}
	if second.UserID != "user-override" {
		t.Fatalf("explicit user id was not honored: %+v", second)
	}
	if second.Queue != domain.QueueHigh || second.Sensitivity != domain.SensitivityHigh {
		t.Fatalf("health mock routed incorrectly: %+v", second)
	}
}
