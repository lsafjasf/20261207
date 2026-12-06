package tracechain

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// WriteJSON marshals v with two-space indentation and a trailing newline.
// Default HTML escaping is kept (so "->" stays faithful to the Go encoder
// output used by the reference artefacts) while UTF-8 text is emitted raw.
func WriteJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

// WriteText writes a rendered text report.
func WriteText(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o644)
}

// WriteArtifacts writes every retained JSON/text deliverable into outDir. The
// mock dataset is copied verbatim from fixturePath so the local mock and the
// archived mock-traces.json stay byte-identical.
func WriteArtifacts(outDir, fixturePath string, report *Report) error {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	if fixturePath != "" {
		raw, err := os.ReadFile(fixturePath)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(outDir, "mock-traces.json"), raw, 0o644); err != nil {
			return err
		}
	}
	outputs := []struct {
		name  string
		value any
	}{
		{"replay-steps.json", report.Replay},
		{"trace-summary.json", report.Summary},
		{"anomalies.json", report.Anomalies},
		{"identifier-diffs.json", report.Identifiers},
	}
	for _, out := range outputs {
		if err := WriteJSON(filepath.Join(outDir, out.name), out.value); err != nil {
			return err
		}
	}
	if err := WriteText(filepath.Join(outDir, "query-timeline.txt"), report.QueryTimeline); err != nil {
		return err
	}
	if err := WriteText(filepath.Join(outDir, "replay-output.txt"), report.ReplayOutput); err != nil {
		return err
	}
	return nil
}
