package adr

import (
	"testing"

	"adr-service/internal/store"
)

func TestDataSurvivesReload(t *testing.T) {
	dir := t.TempDir()
	st, _ := store.New(dir)
	svc, err := NewService(st, fakeSummarizer{})
	if err != nil {
		t.Fatal(err)
	}
	svc.Create(baseCreate("adr-0001"))
	svc.ProcessBatch(BatchInput{
		Source: "b.json",
		Items:  []BatchItem{{DecisionID: "adr-0001", Action: "deprecate", Reason: "old"}},
	})

	reloaded, err := NewService(st, fakeSummarizer{})
	if err != nil {
		t.Fatal(err)
	}
	d, err := reloaded.Get("adr-0001")
	if err != nil {
		t.Fatalf("decisions must reload from JSON: %v", err)
	}
	if d.Latest().Status != StatusDeprecated {
		t.Fatalf("reloaded status wrong: %s", d.Latest().Status)
	}
	batches := reloaded.ListBatches()
	if len(batches) != 1 || batches[0].Status != "processed" {
		t.Fatalf("batches must reload from JSON: %+v", batches)
	}

	// Sequence must keep issuing fresh unique IDs after reload.
	d2, err := reloaded.Create(CreateInput{Title: "next", Status: StatusProposed})
	if err != nil {
		t.Fatal(err)
	}
	if d2.ID == "adr-0001" {
		t.Fatalf("ID generator collided after reload: %s", d2.ID)
	}
}
