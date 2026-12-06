package main

import (
	"errors"
	"fmt"
	"net/http"
)

func (a *App) handleValidate(w http.ResponseWriter, r *http.Request) {
	draftID := r.PathValue("id")
	draft, recording, err := a.lookupDraft(draftID)
	if errors.Is(err, ErrNotFound) {
		notFound(w)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	if draft.Status == "archived" {
		writeError(w, http.StatusConflict, "already_archived", "该说明已完成归档")
		return
	}
	validation := validateDraft(a.store, draft, recording)
	status := "review"
	if !validation.OK {
		status = "needs_changes"
	}
	if err := a.store.Update(func(state *State) error {
		current, err := findDraft(state, draftID)
		if err != nil {
			return err
		}
		current.Validation = validation
		current.Status = status
		current.UpdatedAt = nowString()
		return nil
	}); err != nil {
		serverError(w, err)
		return
	}
	if !validation.OK {
		logFailure(a.store, recording.ID, draftID, "validate", "validation_failed", "说明校验未通过", failedCheckDetails(validation))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         validation.OK,
		"validation": validation,
		"draft":      draft,
	})
}

func (a *App) handleArchive(w http.ResponseWriter, r *http.Request) {
	draftID := r.PathValue("id")
	draft, recording, err := a.lookupDraft(draftID)
	if errors.Is(err, ErrNotFound) {
		notFound(w)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	if draft.Status == "archived" || draft.ArchivedID != "" {
		logFailure(a.store, recording.ID, draftID, "archive", "duplicate_archive", "拒绝重复归档同一说明版本", []string{
			fmt.Sprintf("说明版本 v%d 已归档", draft.Version),
			"历史快照保持不变",
		})
		writeError(w, http.StatusConflict, "already_archived", "该说明版本已经归档，历史快照不会被覆盖")
		return
	}

	validation := validateDraft(a.store, draft, recording)
	draft.Validation = validation
	if !validation.OK {
		_ = a.store.Update(func(state *State) error {
			current, err := findDraft(state, draftID)
			if err != nil {
				return err
			}
			current.Validation = validation
			current.Status = "needs_changes"
			current.UpdatedAt = nowString()
			return nil
		})
		logFailure(a.store, recording.ID, draftID, "archive", "validation_failed", "归档前校验未通过", failedCheckDetails(validation))
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":      map[string]string{"code": "validation_failed", "message": "归档前校验未通过"},
			"validation": validation,
		})
		return
	}

	summary, archive, err := archiveDraft(a.store, draft, recording)
	if errors.Is(err, errValidationFailed) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":      map[string]string{"code": "validation_failed", "message": "归档前校验未通过"},
			"validation": draft.Validation,
		})
		return
	}
	if err != nil {
		logFailure(a.store, recording.ID, draftID, "archive", "write_failed", "归档 JSON 写入失败", []string{err.Error()})
		serverError(w, err)
		return
	}
	if err := a.store.Update(func(state *State) error {
		current, err := findDraft(state, draftID)
		if err != nil {
			return err
		}
		current.Status = "archived"
		current.ArchivedID = summary.ID
		current.Validation = &archive.Validation
		current.UpdatedAt = nowString()
		return nil
	}); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"summary":     summary,
		"archive":     archive,
		"downloadUrl": "/api/archives/" + summary.ID + "/download",
	})
}

func (a *App) lookupDraft(draftID string) (*Draft, *Recording, error) {
	var draft *Draft
	var recording *Recording
	err := a.store.View(func(state *State) error {
		var err error
		draft, err = findDraft(state, draftID)
		if err != nil {
			return err
		}
		for _, candidate := range state.Recordings {
			if candidate.ID == draft.RecordingID {
				recording = candidate
				return nil
			}
		}
		return ErrNotFound
	})
	return draft, recording, err
}

func failedCheckDetails(validation *Validation) []string {
	var details []string
	for _, check := range validation.Checks {
		if check.Status == "fail" {
			details = append(details, check.Label+"："+check.Detail)
		}
	}
	if len(details) == 0 {
		return []string{"未返回具体失败原因"}
	}
	return details
}
