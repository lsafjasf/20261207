package imagestore

import (
	"path/filepath"
	"testing"

	"imagerebind/internal/imaging"
	"imagerebind/internal/mockdata"
)

func TestSaveAndLoadRoundTrip(t *testing.T) {
	store, err := New(filepath.Join(t.TempDir(), "images"))
	if err != nil {
		t.Fatal(err)
	}
	base, _, err := mockdata.BuildSamples()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save("img", 1, base.Format, base.Raw); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load("img", 1)
	if err != nil {
		t.Fatal(err)
	}
	if imaging.ContentHash(loaded.Raw) != imaging.ContentHash(base.Raw) {
		t.Fatal("loaded bytes do not match the saved version")
	}
}
