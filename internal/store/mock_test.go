package store

import (
	"path/filepath"
	"testing"
)

func TestCallSamplesParkUnknownFieldsWithRawRecord(t *testing.T) {
	root := repoRoot(t)
	state := NewStateStore(t.TempDir(), t.TempDir())
	mock := NewMockStore(filepath.Join(root, "testdata"), state)

	samples, err := mock.CallSamples()
	if err != nil {
		t.Fatalf("CallSamples: %v", err)
	}
	if len(samples) != 9 {
		t.Fatalf("expected 9 multi-version samples, got %d", len(samples))
	}

	pending, err := state.LoadPending()
	if err != nil {
		t.Fatalf("LoadPending: %v", err)
	}
	if len(pending) != 11 {
		t.Fatalf("expected 11 unknown fields, got %d", len(pending))
	}

	for _, field := range pending {
		if field.Status != "pending_confirmation" {
			t.Fatalf("unknown field must stay pending: %+v", field)
		}
		if field.RawRecord == nil || field.RawRecord["sampleId"] == nil {
			t.Fatalf("raw record must be retained for reconciliation: %+v", field)
		}
	}

	if _, err = mock.CallSamples(); err != nil {
		t.Fatalf("second load: %v", err)
	}
	pending, _ = state.LoadPending()
	if len(pending) != 11 {
		t.Fatalf("reloading must not duplicate pending fields, got %d", len(pending))
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	return abs
}
