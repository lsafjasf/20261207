package store

import (
	"path/filepath"
	"testing"
)

func TestSaveLoadRoundTripAndMissingFile(t *testing.T) {
	st, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	var missing map[string]string
	if err := st.Load("absent.json", &missing); err != nil {
		t.Fatalf("missing file must load as empty, got %v", err)
	}

	want := map[string]string{"hello": "world"}
	if err := st.Save("doc.json", want); err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := st.Load("doc.json", &got); err != nil {
		t.Fatal(err)
	}
	if got["hello"] != "world" {
		t.Fatalf("round trip mismatch: %v", got)
	}

	// No temp files should remain after the atomic rename.
	matches, _ := filepath.Glob(filepath.Join(st.Dir(), ".commitd-*.tmp"))
	if len(matches) != 0 {
		t.Fatalf("atomic write must clean up temp files, found %v", matches)
	}
}

func TestSaveOverwritePreservesContent(t *testing.T) {
	st, _ := New(t.TempDir())
	type doc struct{ N int }
	if err := st.Save("n.json", doc{N: 1}); err != nil {
		t.Fatal(err)
	}
	if err := st.Save("n.json", doc{N: 2}); err != nil {
		t.Fatal(err)
	}
	var got doc
	if err := st.Load("n.json", &got); err != nil {
		t.Fatal(err)
	}
	if got.N != 2 {
		t.Fatalf("overwrite should persist latest value, got %d", got.N)
	}
}
