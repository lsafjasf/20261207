package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"memorytrace/internal/domain"
)

func TestSaveLoadAtomicRoundTrip(t *testing.T) {
	dir := t.TempDir()
	st := New(dir)
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	state := &domain.State{
		Sources: []*domain.Source{{ID: "SRC-1", Name: "source", Status: domain.SourceActive, CreatedAt: now}},
		Memories: []*domain.Memory{{
			ID: "MEM-1", SourceID: "SRC-1", Topic: "topic", Content: "content",
			Keywords: []string{"keyword"}, Status: domain.MemoryActive, Version: 1, CreatedAt: now,
		}},
		Counters: map[string]int{"MEM": 1},
	}
	if err := st.Save(state); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := os.Stat(st.Path()); err != nil {
		t.Fatalf("state file missing: %v", err)
	}
	matches, err := filepath.Glob(filepath.Join(dir, "*.tmp"))
	if err != nil {
		t.Fatalf("glob temp: %v", err)
	}
	if len(matches) != 0 {
		t.Fatalf("temporary files left behind: %+v", matches)
	}
	loaded, err := st.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(loaded.Sources) != 1 || len(loaded.Memories) != 1 || loaded.Memories[0].ID != "MEM-1" {
		t.Fatalf("round trip lost data: %+v", loaded)
	}
	if loaded.SchemaVersion != domain.SchemaVersion {
		t.Fatalf("schema version=%q, want %q", loaded.SchemaVersion, domain.SchemaVersion)
	}
}

func TestLoadMissingAndCorrupt(t *testing.T) {
	dir := t.TempDir()
	st := New(dir)
	missing, err := st.Load()
	if err != nil {
		t.Fatalf("missing Load: %v", err)
	}
	if missing.SchemaVersion != domain.SchemaVersion || missing.Counters == nil {
		t.Fatalf("missing state not normalized: %+v", missing)
	}
	if err := os.WriteFile(st.Path(), []byte("{not json"), 0o644); err != nil {
		t.Fatalf("write corrupt state: %v", err)
	}
	if _, err := st.Load(); err == nil || !strings.Contains(err.Error(), "parse state") {
		t.Fatalf("corrupt state err=%v, want parse error", err)
	}
}
