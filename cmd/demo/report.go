package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/lsafjasf/20261207/internal/engine"
	"github.com/lsafjasf/20261207/internal/model"
	"github.com/lsafjasf/20261207/internal/store"
)

// check is one executable acceptance assertion.
type check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

type reporter struct {
	mu     sync.Mutex
	checks []check
}

func (r *reporter) Check(name string, ok bool, detail string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.checks = append(r.checks, check{Name: name, OK: ok, Detail: detail})
	tag := "[OK]  "
	if !ok {
		tag = "[FAIL]"
	}
	fmt.Printf("  %s %s %s\n", tag, name, detail)
	return ok
}

func (r *reporter) Failed() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, c := range r.checks {
		if !c.OK {
			n++
		}
	}
	return n
}

func viewState(eng *engine.Engine, fn func(*store.State)) {
	if err := eng.Store().View(func(st *store.State) error {
		fn(st)
		return nil
	}); err != nil {
		panic(err)
	}
}

func entryByID(rep *model.ReconcileReport, id string) *model.DiffEntry {
	for i := range rep.Entries {
		if rep.Entries[i].ObjectID == id {
			return &rep.Entries[i]
		}
	}
	return nil
}

func contains(haystack, needle string) bool {
	return strings.Contains(haystack, needle)
}

// demoResult is the machine-readable acceptance artifact.
type demoResult struct {
	GeneratedAt time.Time      `json:"generated_at"`
	DataDir     string         `json:"data_dir"`
	BaseTime    time.Time      `json:"base_time"`
	Checks      []check        `json:"checks"`
	Failed      int            `json:"failed"`
	Counts      map[string]int `json:"reconcile_counts"`
	JSONFiles   []string       `json:"json_files"`
	Final       map[string]any `json:"final_objects"`
}

func writeDemoResult(path string, res demoResult) error {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func listJSONFiles(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			out = append(out, e.Name())
		}
	}
	return out
}
