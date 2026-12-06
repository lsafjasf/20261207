package main

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var errValidationFailed = errors.New("validation failed")

func archiveDraft(store *Store, draft *Draft, recording *Recording) (ArchiveSummary, Archive, error) {
	if draft.Status == "archived" || draft.ArchivedID != "" {
		return ArchiveSummary{}, Archive{}, fmt.Errorf("draft already archived")
	}
	validation := validateDraft(store, draft, recording)
	draft.Validation = validation
	if !validation.OK {
		return ArchiveSummary{}, Archive{}, errValidationFailed
	}

	now := nowString()
	id := newID("arc")
	file := archiveFileName(recording.ID, draft.Version)
	steps := make([]ArchiveStep, 0, len(draft.Steps))
	mergedSteps := 0
	maskedShots := 0
	for _, step := range draft.Steps {
		if step.MergedCount > 1 {
			mergedSteps++
		}
		if step.Screenshot.Masked {
			maskedShots++
		}
		steps = append(steps, ArchiveStep{
			ID:              step.ID,
			Position:        step.Position,
			Title:           step.Title,
			Description:     step.Description,
			StartMS:         step.StartMS,
			EndMS:           step.EndMS,
			ActionTimesMS:   append([]int64(nil), step.ActionTimesMS...),
			Screenshot:      step.Screenshot,
			OCRText:         step.OCRText,
			Target:          cloneRegion(step.Target),
			MaskedRegions:   append([]Region(nil), step.MaskedRegions...),
			MergedCount:     step.MergedCount,
			SourceFrameIDs:  append([]string(nil), step.SourceFrameIDs...),
			PointerEvidence: append([]PointerEvidence(nil), step.PointerEvidence...),
		})
	}
	archive := Archive{
		SchemaVersion:      1,
		ID:                 id,
		InstructionVersion: draft.Version,
		ArchivedAt:         now,
		ReviewedAt:         now,
		Steps:              steps,
		Validation:         *validation,
		Recording: RecordingSummary{
			ID:          recording.ID,
			Name:        recording.Name,
			Source:      recording.Source,
			CapturedAt:  recording.CapturedAt,
			DurationMS:  recording.DurationMS,
			WindowTitle: recording.WindowTitle,
		},
		Metadata: ArchiveMetadata{
			Generator:      "stepsnap-go-stdlib",
			LocalOnly:      true,
			MockRecognizer: true,
			Reviewer:       "local-reviewer",
		},
	}
	summary := ArchiveSummary{
		ID:            id,
		RecordingID:   recording.ID,
		RecordingName: recording.Name,
		Version:       draft.Version,
		StepCount:     len(steps),
		ArchivedAt:    now,
		File:          file,
		MergedSteps:   mergedSteps,
		MaskedShots:   maskedShots,
	}
	if err := store.WriteArchive(summary, archive); err != nil {
		return ArchiveSummary{}, Archive{}, err
	}
	return summary, archive, nil
}

func archiveFileName(recordingID string, version int) string {
	safe := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, recordingID)
	return fmt.Sprintf("%s-v%d.json", safe, version)
}

func seedFailures(draft *Draft, recordingName string) []Failure {
	now := time.Now().UTC()
	return []Failure{
		{
			ID:          newID("fail"),
			RecordingID: "rec-payment",
			DraftID:     draft.ID,
			Stage:       "validate",
			Code:        "pointer_evidence",
			Message:     "首次识别时重复点击未合并，鼠标轨迹校验失败",
			Details:     []string{"步骤「确认提交」出现两个相同动作", "已启用语义动作合并后重新进入审批"},
			CreatedAt:   now.Add(-97 * time.Minute).Format(time.RFC3339),
		},
		{
			ID:          newID("fail"),
			RecordingID: "rec-profile",
			Stage:       "archive",
			Code:        "duplicate_version",
			Message:     "账号手机号变更录屏曾尝试重复归档同一说明版本",
			Details:     []string{"归档被拒绝，历史快照未覆盖", "保留原 JSON 文件与失败记录"},
			CreatedAt:   now.Add(-25 * time.Hour).Format(time.RFC3339),
		},
	}
}

func logFailure(store *Store, recordingID, draftID, stage, code, message string, details []string) {
	failure := Failure{
		ID:          newID("fail"),
		RecordingID: recordingID,
		DraftID:     draftID,
		Stage:       stage,
		Code:        code,
		Message:     message,
		Details:     details,
		CreatedAt:   nowString(),
	}
	_ = store.Update(func(state *State) error {
		state.Failures = append([]Failure{failure}, state.Failures...)
		return nil
	})
}
