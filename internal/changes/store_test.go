package changes

import (
	"errors"
	"testing"

	"mutriage/domain"
)

func TestStoreAndLines(t *testing.T) {
	store := New()
	fv := domain.FileVersion{Path: "a.go", Version: "v1", SHA256: "h"}
	c := domain.Change{
		ID: "c1", File: fv,
		Lines: []domain.LineRange{{Start: 1, End: 3}, {Start: 3, End: 4}},
	}
	if err := store.Add(c); err != nil {
		t.Fatal(err)
	}
	if err := store.Add(c); err == nil {
		t.Fatal("duplicate change should error")
	}

	got, err := store.Get("c1")
	if err != nil || got.ID != "c1" {
		t.Fatalf("get = %+v err=%v", got, err)
	}
	if _, err := store.Get("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing err = %v, want ErrNotFound", err)
	}

	lines := Lines(c)
	want := []int{1, 2, 3, 4}
	if len(lines) != len(want) {
		t.Fatalf("lines = %v, want %v (sorted, deduped)", lines, want)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("lines[%d] = %d, want %d", i, lines[i], want[i])
		}
	}

	if len(store.ByFile(fv)) != 1 {
		t.Fatal("ByFile should find the change")
	}
}
