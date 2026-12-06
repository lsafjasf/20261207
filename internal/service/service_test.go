package service_test

import (
	"path/filepath"
	"testing"

	"notescribe/internal/auth"
	"notescribe/internal/model"
	"notescribe/internal/recognize"
	"notescribe/internal/service"
	"notescribe/internal/store"
)

func newService(t *testing.T) (*service.Service, *store.Store) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "data")
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	return service.New(st, recognize.NewEngine()), st
}

func approver() auth.User {
	u, _ := auth.Resolve("u-approver")
	return u
}

func TestRerunPreservesConfirmedWordsAndInk(t *testing.T) {
	svc, st := newService(t)
	u := approver()
	if _, err := svc.SeedMock(u); err != nil {
		t.Fatal(err)
	}

	view, err := svc.GetPage(u, "page-scribble")
	if err != nil {
		t.Fatal(err)
	}
	var target model.Word
	for _, w := range view.Words {
		if w.Status == model.StatusPending {
			target = w
			break
		}
	}
	confirmed, err := svc.ConfirmWord(u, target.ID, target.Selected)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Rerun(u, "page-scribble"); err != nil {
		t.Fatal(err)
	}
	words, err := st.LoadWords()
	if err != nil {
		t.Fatal(err)
	}
	var after model.Word
	for _, w := range words {
		if w.ID == confirmed.ID {
			after = w
		}
	}
	if after.ID == "" {
		t.Fatal("confirmed word disappeared after rerun")
	}
	if after.Status != model.StatusConfirmed || after.Selected != confirmed.Selected {
		t.Fatalf("confirmed state changed: %+v", after)
	}
	if after.InkRegionPath != confirmed.InkRegionPath || after.InkRegionPath == "" {
		t.Fatalf("ink region must be retained: %q vs %q", after.InkRegionPath, confirmed.InkRegionPath)
	}
	if after.BBox != confirmed.BBox {
		t.Fatalf("bbox changed: %+v vs %+v", after.BBox, confirmed.BBox)
	}
}

func TestAnnotationBlockedAfterConfirm(t *testing.T) {
	svc, _ := newService(t)
	u := approver()
	if _, err := svc.SeedMock(u); err != nil {
		t.Fatal(err)
	}
	view, _ := svc.GetPage(u, "page-mixed")
	target := view.Words[0]
	if _, err := svc.ConfirmWord(u, target.ID, target.Selected); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Annotate(u, target.ID, "no overwrite"); err != service.ErrAlreadyConfirmed {
		t.Fatalf("expected ErrAlreadyConfirmed, got %v", err)
	}
}

func TestCompletionRequiresAllWordsResolved(t *testing.T) {
	svc, _ := newService(t)
	u := approver()
	if _, err := svc.SeedMock(u); err != nil {
		t.Fatal(err)
	}
	// ingest -> review -> confirmation 两次推进合法。
	if _, err := svc.AdvanceStage(u, "page-mixed"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AdvanceStage(u, "page-mixed"); err != nil {
		t.Fatal(err)
	}
	// 仍有待确认词条时完成阶段必须失败。
	if _, err := svc.AdvanceStage(u, "page-mixed"); err == nil {
		t.Fatal("expected completion to be blocked with pending words")
	}
}
