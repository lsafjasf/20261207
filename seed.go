package main

import (
	"fmt"
)

func seedIfEmpty(store *Store) error {
	empty := false
	if err := store.View(func(state *State) error {
		empty = len(state.Recordings) == 0
		return nil
	}); err != nil {
		return err
	}
	if !empty {
		return nil
	}

	recordings := mockRecordings()
	paymentDraft, err := AnalyzeRecording(store, recordings[0], 1)
	if err != nil {
		return fmt.Errorf("seed payment analysis: %w", err)
	}
	profileDraft, err := AnalyzeRecording(store, recordings[1], 1)
	if err != nil {
		return fmt.Errorf("seed profile analysis: %w", err)
	}
	for i := range profileDraft.Steps {
		profileDraft.Steps[i].Reviewed = true
	}

	if err := store.Update(func(state *State) error {
		state.Recordings = append(state.Recordings, recordings...)
		state.Drafts = append(state.Drafts, paymentDraft, profileDraft)
		return nil
	}); err != nil {
		return err
	}

	summary, _, err := archiveDraft(store, profileDraft, recordings[1])
	if err != nil {
		return fmt.Errorf("seed profile archive: %w", err)
	}
	if err := store.Update(func(state *State) error {
		for _, draft := range state.Drafts {
			if draft.ID == profileDraft.ID {
				draft.Status = "archived"
				draft.ArchivedID = summary.ID
				draft.Validation = profileDraft.Validation
				draft.UpdatedAt = nowString()
			}
		}
		state.Failures = append(seedFailures(paymentDraft, recordings[0].Name), state.Failures...)
		return nil
	}); err != nil {
		return err
	}
	return nil
}
