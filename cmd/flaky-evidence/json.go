package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"flaky-evidence/internal/engine"
	"flaky-evidence/internal/model"
)

func writeJSONFile(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func printJSON(v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(raw))
	return nil
}

func ensureDir(dir string) error { return os.MkdirAll(dir, 0o755) }

func writeFile(path string, raw []byte) error { return os.WriteFile(path, raw, 0o644) }

func toMap(v any) (map[string]any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return m, nil
}

func campaignView(c *model.Campaign, current model.CodeVersion) map[string]any {
	m, _ := toMap(c)
	fresh := engine.Freshness(c, current)
	m["freshness"] = fresh
	m["stale"] = fresh.Stale
	m["effective_status"] = fresh.EffectiveStatus
	if fresh.Stale {
		m["auto_pass"] = false
		m["requires_manual_review"] = true
	}
	if failure := engine.MinimalFailure(c); failure != nil && failure.Repro != nil {
		m["minimal_reproduction"] = failure.Repro
		m["minimal_reproduction_attempt"] = failure.Index
	}
	return m
}
