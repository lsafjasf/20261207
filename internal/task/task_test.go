package task_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"vqasvc/internal/archive"
	"vqasvc/internal/region"
	"vqasvc/internal/scene"
	"vqasvc/internal/task"
	"vqasvc/internal/vqa"
)

func setup(t *testing.T) (*scene.Store, *region.Registry, *task.Manager, string) {
	t.Helper()
	dir := t.TempDir()
	arc, err := archive.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	scenes := scene.NewStore()
	regions := region.NewRegistry()
	mgr := task.NewManager(scenes, regions, vqa.NewEngine(), arc)
	return scenes, regions, mgr, dir
}

func readArchive[T any](t *testing.T, dir, name string) []T {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	var out []T
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAnswerBoundToRegionVersionAndTime(t *testing.T) {
	_, regions, mgr, _ := setup(t)
	taskObj, err := mgr.Create("street", "sign 是什么颜色", "tester")
	if err != nil {
		t.Fatal(err)
	}
	ans := taskObj.CurrentAnswer()
	if ans == nil || ans.RegionID == "" {
		t.Fatalf("expected grounded answer, got %+v", ans)
	}
	if ans.ObjectVersion != 1 || ans.AnsweredAt.IsZero() {
		t.Fatalf("answer must bind object version and time: %+v", ans)
	}
	reg, ok := regions.Get(ans.RegionID)
	if !ok || reg.Invalid || reg.ObjectID != "sign-1" {
		t.Fatalf("region mismatch: %+v", reg)
	}
	if taskObj.Stage != task.StageCompleted || len(taskObj.StageHistory) < 4 {
		t.Fatalf("expected staged history, got %+v", taskObj.StageHistory)
	}
}

func TestMoveInvalidatesRegionAndRegenerates(t *testing.T) {
	scenes, regions, mgr, dir := setup(t)
	taskObj, err := mgr.Create("street", "car 在哪里", "caller-7")
	if err != nil {
		t.Fatal(err)
	}
	// Multi-instance question is ambiguous; ask again with qualifier.
	if taskObj.CurrentAnswer().Status != task.AnswerClarifyNeeded {
		t.Fatalf("expected ambiguity, got %+v", taskObj.CurrentAnswer())
	}
	taskObj, err = mgr.Create("street", "左边的 car 在哪里", "caller-7")
	if err != nil {
		t.Fatal(err)
	}
	first := taskObj.CurrentAnswer()
	if first.ObjectID != "car-1" || first.RegionID == "" {
		t.Fatalf("expected evidence on car-1, got %+v", first)
	}
	if _, err := scenes.MoveObject("street", "car-1", 200, 200); err != nil {
		t.Fatal(err)
	}
	reg, _ := regions.Get(first.RegionID)
	if !reg.Invalid || reg.InvalidReason != "object_moved" {
		t.Fatalf("region should be invalid after move: %+v", reg)
	}
	got, _ := mgr.Get(taskObj.ID)
	cur := got.CurrentAnswer()
	if cur.Generation != 2 || cur.ObjectID != "car-1" || cur.ObjectVersion != 2 {
		t.Fatalf("expected regenerated answer on same object v2, got %+v", cur)
	}
	if cur.RegionID == first.RegionID {
		t.Fatal("regenerated answer must mint a new region")
	}
	if got.Caller != "caller-7" || got.Status != "open" || got.ProcessingState != "idle" {
		t.Fatalf("status/processing state/caller must be preserved: %+v", got)
	}
	staleRefs := readArchive[archive.StaleRefRecord](t, dir, archive.StaleRefsFile)
	if len(staleRefs) != 1 || staleRefs[0].RegionID != first.RegionID ||
		staleRefs[0].OldVersion != 1 || staleRefs[0].NewVersion != 2 ||
		staleRefs[0].Caller != "caller-7" {
		t.Fatalf("stale ref archive mismatch: %+v", staleRefs)
	}
}

func TestNoSimilarColorSubstitution(t *testing.T) {
	scenes, _, mgr, _ := setup(t)
	taskObj, err := mgr.Create("desk", "左边的 cup 是什么颜色", "caller-9")
	if err != nil {
		t.Fatal(err)
	}
	first := taskObj.CurrentAnswer()
	if first.ObjectID != "cup-1" {
		t.Fatalf("expected cup-1, got %+v", first)
	}
	if _, err := scenes.MoveObject("desk", "cup-1", 90, 90); err != nil {
		t.Fatal(err)
	}
	got, _ := mgr.Get(taskObj.ID)
	cur := got.CurrentAnswer()
	if cur.ObjectID != "cup-1" {
		t.Fatalf("evidence must stay on cup-1, never same-color book-1/cup-2: %+v", cur)
	}
}

func TestRejectArchivedAndRegenerated(t *testing.T) {
	_, _, mgr, dir := setup(t)
	taskObj, err := mgr.Create("street", "sign 是什么颜色", "caller-3")
	if err != nil {
		t.Fatal(err)
	}
	first := taskObj.CurrentAnswer()
	got, err := mgr.Reject(taskObj.ID, "reviewer-1", "颜色判断错误")
	if err != nil {
		t.Fatal(err)
	}
	if got.Answers[0].Status != task.AnswerRejected {
		t.Fatalf("first answer should be rejected: %+v", got.Answers[0])
	}
	if got.CurrentAnswer().Generation != 2 {
		t.Fatalf("expected regenerated answer, got %+v", got.CurrentAnswer())
	}
	records := readArchive[archive.RejectionRecord](t, dir, archive.RejectionsFile)
	if len(records) != 1 || records[0].AnswerID != first.ID ||
		records[0].Reviewer != "reviewer-1" || records[0].Caller != "caller-3" {
		t.Fatalf("rejection archive mismatch: %+v", records)
	}
}
