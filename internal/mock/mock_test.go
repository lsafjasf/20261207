package mock

import "testing"

func TestFixtureContainsSimilarConflictingMemories(t *testing.T) {
	fixture, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(fixture.Sources) != 3 || len(fixture.Memories) != 4 {
		t.Fatalf("fixture sizes sources=%d memories=%d", len(fixture.Sources), len(fixture.Memories))
	}
	var refunds []string
	for _, mem := range fixture.Memories {
		if mem.ConflictGroup == "refund-window" {
			refunds = append(refunds, mem.Content)
		}
	}
	if len(refunds) != 2 {
		t.Fatalf("refund conflict candidates=%d, want 2", len(refunds))
	}
	if refunds[0] == refunds[1] {
		t.Fatalf("conflict fixture is not actually conflicting: %+v", refunds)
	}
}
