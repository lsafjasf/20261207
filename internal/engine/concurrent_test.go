package engine

import (
	"errors"
	"sync"
	"testing"
)

func TestConcurrentCorrectionsAreSerialized(t *testing.T) {
	eng := newTestEngine(t)
	docID := seedDoc(t, eng)

	const workers = 16
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			target := "己"
			if i%2 == 0 {
				target = "已"
			}
			_, err := eng.ApplyCorrection(docID, CorrectionInput{
				FragmentID: "f1", Offset: 1, NewChar: target,
			})
			if err != nil && !errors.Is(err, ErrUnchanged) {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent correction: %v", err)
	}

	history, err := eng.History()
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	total := 0
	for _, rec := range history {
		total += rec.Occurrences
	}
	frag := eng.docs[docID].Fragments["f1"]
	// Version advances once per actual change; every applied change is counted
	// exactly once across the deduplicated history records.
	if frag.Version != int64(total)+1 {
		t.Fatalf("version %d inconsistent with history occurrences %d", frag.Version, total)
	}
}
