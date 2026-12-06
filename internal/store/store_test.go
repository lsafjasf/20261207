package store

import (
	"os"
	"path/filepath"
	"testing"

	"memoryd/internal/model"
)

func TestOpenPersistsStateAndRecoversMaps(t *testing.T) {
	dir := t.TempDir()
	first, err := Open(dir)
	if err != nil {
		t.Fatalf("open first: %v", err)
	}
	err = first.Update(func(st *model.State) error {
		version := st.AdvanceVersion()
		st.Memories["mem-1"] = &model.Memory{
			ID: "mem-1", Kind: "fact", Content: "persisted", Version: 1,
			Status: model.MemoryActive,
		}
		st.Receipts = append(st.Receipts, &model.Receipt{
			ID: "receipt-1", Version: version, Operation: "create", Status: "succeeded",
		})
		return nil
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}

	second, err := Open(dir)
	if err != nil {
		t.Fatalf("open second: %v", err)
	}
	var memory *model.Memory
	second.View(func(st *model.State) {
		if m := st.Memories["mem-1"]; m != nil {
			copy := *m
			memory = &copy
		}
	})
	if memory == nil || memory.Content != "persisted" {
		t.Fatalf("memory not restored: %+v", memory)
	}
}

func TestWriteJSONAtomicReplacesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "value.json")
	if err := WriteJSONAtomic(path, map[string]string{"first": "value"}); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if err := WriteJSONAtomic(path, map[string]string{"second": "value"}); err != nil {
		t.Fatalf("second write: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(data) == "" || !contains(string(data), "second") {
		t.Fatalf("unexpected file content: %s", data)
	}
}

func contains(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
