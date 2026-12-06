package version

import (
	"os"
	"path/filepath"
	"testing"

	"flaky-evidence/internal/model"
)

func TestFingerprintChangesWithSourceAndIsStable(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module demo\n\ngo 1.24\n")
	write("main.go", "package main\n")
	write("mock/samples.json", `{"version":"local-mock-1.0"}`)
	write("README.md", "not part of the fingerprint")

	first, files, err := Fingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := Fingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("fingerprint is not stable: %s != %s", first, second)
	}
	if len(files) != 3 {
		t.Fatalf("expected 3 source inputs, got %d: %+v", len(files), files)
	}

	write("main.go", "package main\n\nfunc main() {}\n")
	third, _, err := Fingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}
	if third == first {
		t.Fatal("fingerprint did not change after a source edit")
	}
}

func TestCompareExpiresOldConclusions(t *testing.T) {
	archived := model.CodeVersion{Fingerprint: "aaaa"}
	current := model.CodeVersion{Fingerprint: "aaaa"}
	if stale, reason := Compare(archived, current); stale {
		t.Fatalf("equal fingerprints should be fresh: %s", reason)
	}
	current.Fingerprint = "bbbb"
	stale, reason := Compare(archived, current)
	if !stale || reason == "" {
		t.Fatalf("changed fingerprint should be stale, got stale=%t reason=%q", stale, reason)
	}
}

func TestCaptureUsesAbsoluteModuleDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module demo\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cv, err := Capture(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cv.ModuleDir != dir {
		t.Fatalf("module dir should be absolute: got %q want %q", cv.ModuleDir, dir)
	}
	if cv.Fingerprint == "" || cv.FingerprintAlgorithm != FingerprintAlgorithm {
		t.Fatalf("missing fingerprint metadata: %+v", cv)
	}
}
