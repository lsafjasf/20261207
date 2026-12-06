package pipeline

import (
	"errors"
	"time"

	"voicetask/internal/domain"
)

var ErrFinalized = errors.New("submission already finalized")

type Decision struct {
	ItemID  string `json:"item_id"`
	Confirm bool   `json:"confirm"`
	Actor   string `json:"actor"`
}

// DecideItem 对单个候选项逐项确认/驳回。低置信负责人项即使被自动流程
// 碰到也不会自动指派：只有显式 confirm 才会写入任务。
func (p *Pipeline) DecideItem(submissionID string, d Decision) (*domain.ExtractedItem, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	sub, ok := p.submissions[submissionID]
	if !ok {
		return nil, errors.New("submission not found")
	}
	if sub.Status == domain.SubmissionFinalized {
		return nil, ErrFinalized
	}

	for _, item := range sub.Items {
		if item.ID != d.ItemID {
			continue
		}
		now := p.now()
		old := string(item.Status)
		if d.Confirm {
			item.Status = domain.ItemConfirmed
		} else {
			item.Status = domain.ItemRejected
		}
		item.DecidedBy = d.Actor
		item.DecidedAt = &now
		sub.Revisions = append(sub.Revisions, domain.Revision{
			At: now, Actor: defaultActor(d.Actor), Field: string(item.Kind) + "." + item.ID,
			OldValue: old, NewValue: string(item.Status), Reason: "item-review",
		})
		sub.UpdatedAt = now
		return item, nil
	}
	return nil, errors.New("item not found")
}

// Finalize 定稿：自动通过高置信项；低置信负责人未显式确认则阻断建任务，
// 并将失败证据与去重后的数据投递到 JSON 文件。
func (p *Pipeline) Finalize(submissionID, actor string) (*domain.OutboxRecord, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	sub, ok := p.submissions[submissionID]
	if !ok {
		return nil, errors.New("submission not found")
	}
	if sub.Status == domain.SubmissionFinalized {
		return nil, ErrFinalized
	}
	now := p.now()

	var blocked []domain.FailureEvidence

	for _, item := range sub.Items {
		if item.Status != domain.ItemPending {
			continue
		}
		switch item.Kind {
		case domain.KindAssignee:
			if item.AutoEligible {
				item.Status = domain.ItemConfirmed
				item.DecidedBy = "system-auto"
				item.DecidedAt = &now
			} else {
				// 低置信人名不能自动指派：保留证据并阻断。
				blocked = append(blocked, domain.FailureEvidence{
					Reason: "low-confidence-assignee-not-auto-assigned",
					ItemID: item.ID, SourceText: item.SourceText,
					Speaker: item.Speaker, Range: item.Range,
					Candidates: item.Value.Assignee.Candidates, At: now,
				})
			}
		default:
			if item.AutoEligible {
				item.Status = domain.ItemConfirmed
				item.DecidedBy = "system-auto"
				item.DecidedAt = &now
			} else {
				item.Status = domain.ItemRejected
				item.DecidedBy = "system-auto"
				item.DecidedAt = &now
			}
		}
	}

	sub.Status = domain.SubmissionFinalized
	sub.UpdatedAt = now

	record := p.buildRecord(sub, blocked, now)
	if err := p.emit(record); err != nil {
		return nil, err
	}
	return record, nil
}

func (p *Pipeline) buildRecord(sub *domain.Submission, blocked []domain.FailureEvidence, now time.Time) *domain.OutboxRecord {
	audioRanges := dedupAudioRanges(sub.AudioRanges)
	transcripts := dedupTranscriptVersions(sub.TranscriptVersions)
	revisions := dedupRevisions(sub.Revisions)

	record := &domain.OutboxRecord{
		RecordID:           "rec-" + sub.ID,
		Submission:         sub,
		AudioRanges:        audioRanges,
		TranscriptVersions: transcripts,
		Revisions:          revisions,
		EmittedAt:          now,
	}

	if len(blocked) > 0 {
		record.Blocked = &domain.BlockedMatter{
			SubmissionID: sub.ID, MatterKey: sub.MatterKey, Evidences: blocked,
		}
		return record
	}

	task := buildTask(sub, now)
	if task == nil {
		record.Blocked = &domain.BlockedMatter{
			SubmissionID: sub.ID, MatterKey: sub.MatterKey,
			Evidences: []domain.FailureEvidence{{
				Reason: "no-confirmed-title", At: now, Speaker: sub.Speaker,
			}},
		}
		return record
	}
	record.Task = task
	return record
}

func buildTask(sub *domain.Submission, now time.Time) *domain.Task {
	task := &domain.Task{
		ID: "task-" + sub.ID, SubmissionID: sub.ID, MatterKey: sub.MatterKey,
		SourceSpeaker: sub.Speaker, CreatedAt: now,
	}
	confidenceSum, confCount := 0.0, 0

	for _, item := range sub.Items {
		if item.Status != domain.ItemConfirmed {
			continue
		}
		confidenceSum += item.Confidence
		confCount++
		switch item.Kind {
		case domain.KindTitle:
			task.Title = item.SourceText
		case domain.KindDeadline:
			if item.Value.DueDate != nil {
				task.DueDate = item.Value.DueDate.Date
			}
		case domain.KindAssignee:
			if item.Value.Assignee != nil && len(item.Value.Assignee.Candidates) > 0 {
				task.AssigneeID = item.Value.Assignee.Candidates[0].ContactID
			}
		}
	}

	if task.Title == "" {
		return nil
	}
	if confCount > 0 {
		task.Confidence = round2(confidenceSum / float64(confCount))
	}
	return task
}

func defaultActor(actor string) string {
	if actor == "" {
		return "reviewer"
	}
	return actor
}

func round2(v float64) float64 {
	b := int(v*100 + 0.5)
	return float64(b) / 100
}
