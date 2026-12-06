package mockmodel

import (
	"path/filepath"
	"testing"

	"imagerebind/internal/mockdata"
)

func TestRecognizeDeterministic(t *testing.T) {
	dir := t.TempDir()
	model := NewModel(filepath.Join(dir, "failures.jsonl"))
	model.FailureRate = 0
	img := mockdata.BuildBase()
	req := Request{ImageID: "a", Version: 2, Width: 96, Height: 96, MaxCandidates: 3}

	first, err := model.Recognize(req, img)
	if err != nil {
		t.Fatal(err)
	}
	second, err := model.Recognize(req, img)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 3 || len(second) != 3 {
		t.Fatalf("want 3 candidates each, got %d/%d", len(first), len(second))
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("candidate %d differs across runs: %+v vs %+v", i, first[i], second[i])
		}
	}
}

func TestForcedFailureWritesJSONL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "failures.jsonl")
	model := NewModel(path)
	model.ForceNextFailure()
	img := mockdata.BuildBase()
	if _, err := model.Recognize(Request{ImageID: "a", Version: 1, Width: 96, Height: 96}, img); err == nil {
		t.Fatal("expected forced failure")
	}
	records, err := ReadFailures(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Reason == "" {
		t.Fatalf("unexpected failure records: %+v", records)
	}
}
