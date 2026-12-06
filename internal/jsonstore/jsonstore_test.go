package jsonstore

import (
	"path/filepath"
	"testing"
)

type payload struct {
	Name  string   `json:"name"`
	Lines []int    `json:"lines"`
	Tags  []string `json:"tags"`
}

func TestWriteAtomicAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "state.json")
	want := payload{Name: "demo", Lines: []int{1, 2, 3}, Tags: []string{"a", "b"}}
	if err := WriteAtomic(path, want); err != nil {
		t.Fatal(err)
	}

	var got payload
	found, err := Load(path, &got)
	if err != nil || !found {
		t.Fatalf("load found=%v err=%v", found, err)
	}
	if got.Name != want.Name || len(got.Lines) != 3 || got.Tags[1] != "b" {
		t.Fatalf("round trip mismatch: %+v", got)
	}
}

func TestLoadMissingFile(t *testing.T) {
	var got payload
	found, err := Load(filepath.Join(t.TempDir(), "absent.json"), &got)
	if err != nil || found {
		t.Fatalf("missing file found=%v err=%v", found, err)
	}
}
