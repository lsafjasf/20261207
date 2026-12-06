package plan

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSafeJoinStaysInsideRoot(t *testing.T) {
	root := t.TempDir()
	good := []string{"main.go", "a/b/c.go", "./a/../b.go"}
	for _, name := range good {
		full, err := SafeJoin(root, name)
		if err != nil {
			t.Fatalf("SafeJoin(%q): %v", name, err)
		}
		rel, err := filepath.Rel(root, full)
		if err != nil || rel == ".." {
			t.Fatalf("result %q outside root", full)
		}
	}
	bad := []string{"../escape.go", "../../etc/passwd", "/abs/path.go", ""}
	for _, name := range bad {
		if _, err := SafeJoin(root, name); err == nil {
			t.Fatalf("expected SafeJoin(%q) to fail", name)
		}
	}
}

func TestSafeJoinRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.go")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link.go")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	if _, err := SafeJoin(root, "link.go"); err == nil {
		t.Fatal("expected symlink to be rejected")
	}
}

func TestEnvPrefix(t *testing.T) {
	if got := envPrefix("hello-svc"); got != "HELLO_SVC_" {
		t.Fatalf("env prefix = %q", got)
	}
}
