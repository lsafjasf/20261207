package review

import (
	"fmt"
	"strings"
	"time"
)

func (s *Service) ApplySubmission(submission Submission) (*ApplyReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if strings.TrimSpace(submission.ID) == "" {
		return nil, fmt.Errorf("%w: submission id is required", ErrInvalid)
	}
	if strings.TrimSpace(submission.Repo) == "" {
		return nil, fmt.Errorf("%w: repository is required", ErrInvalid)
	}
	for _, comment := range submission.Comments {
		if err := validateIncomingComment(comment); err != nil {
			return nil, err
		}
		for _, action := range comment.Actions {
			if err := validateAction(action); err != nil {
				return nil, err
			}
		}
	}
	for _, action := range submission.Actions {
		if err := validateAction(action); err != nil {
			return nil, err
		}
	}

	now := s.now().UTC()
	if submission.SubmittedAt.IsZero() {
		submission.SubmittedAt = now
	} else {
		submission.SubmittedAt = submission.SubmittedAt.UTC()
	}
	if existing := s.executionBySubmissionLocked(submission.ID); existing != nil {
		return s.reportFromExecutionLocked(existing), nil
	}

	revision := submission.Revision
	revision.Repo = submission.Repo
	if strings.TrimSpace(revision.ID) == "" {
		revision.ID = DeterministicID("rev", submission.Repo, revision.CommitSHA, submission.ID)
	}
	if revision.CreatedAt.IsZero() {
		revision.CreatedAt = submission.SubmittedAt
	} else {
		revision.CreatedAt = revision.CreatedAt.UTC()
	}
	s.upsertRevisionLocked(revision)

	leaseRef, err := s.activeLeaseRefLocked(submission.LeaseID, "repo:"+submission.Repo)
	if err != nil {
		return nil, err
	}

	version := firstNonEmpty(submission.ResultVersion, "review-exec/v1.0.0")
	execution := ExecutionResult{
		ID:                 DeterministicID("exec", submission.ID),
		SubmissionID:       submission.ID,
		Repo:               submission.Repo,
		Round:              submission.Round,
		Version:            version,
		AnalyzerVersion:    submission.AnalyzerVersion,
		ResultVersion:      submission.ResultVersion,
		RevisionID:         revision.ID,
		CommitSHA:          revision.CommitSHA,
		Status:             "completed",
		StartedAt:          submission.SubmittedAt,
		FinishedAt:         now,
		Evidence:           append([]Evidence{}, submission.Evidence...),
		Turns:              []Turn{},
		AffectedCommentIDs: []string{},
		ReceivedCount:      len(submission.Comments),
	}
	for _, turn := range submission.Turns {
		execution.Turns = append(execution.Turns, normalizeTurn(turn, execution.ID, version, now))
	}
	resultTurn := Turn{
		ID:          execution.ID + ":result",
		ExecutionID: execution.ID,
		Version:     version,
		Role:        "analyzer",
		Author:      firstNonEmpty(submission.Executor, submission.AnalyzerVersion, "review-service"),
		At:          now,
		Kind:        "execution-result",
		Content:     fmt.Sprintf("执行结果 %s 已保留 %d 条对话；接收 %d 条评论", version, len(execution.Turns), len(submission.Comments)),
	}
	execution.Turns = append(execution.Turns, normalizeTurn(resultTurn, execution.ID, version, now))

	report := &ApplyReport{
		SubmissionID:       submission.ID,
		ExecutionID:        execution.ID,
		Version:            version,
		Repo:               submission.Repo,
		Received:           len(submission.Comments),
		AffectedCommentIDs: []string{},
	}
	affectedOrder := []string{}
	affected := map[string]*Comment{}
	staleReferences := []StaleReference{}

	for _, incoming := range submission.Comments {
		key := DedupeKey(submission.Repo, incoming.Path, incoming.Line, incoming.IssueType, incoming.SuggestedVersion)
		source := s.sourceRefLocked(submission, incoming, revision)

		if reason, note, stale := CheckStaleAnchor(revision, incoming); stale {
			reference := StaleReference{
				DedupeKey:    key,
				Repo:         submission.Repo,
				Path:         NormalizePath(incoming.Path),
				Line:         incoming.Line,
				Reason:       reason,
				SubmissionID: submission.ID,
				At:           now,
				Note:         note,
			}
			staleReferences = append(staleReferences, reference)
			s.state.StaleReferences = append(s.state.StaleReferences, reference)
			execution.StaleCount++
			report.Stale = execution.StaleCount
			if comment := s.findStaleCommentLocked(submission.Repo, incoming, key); comment != nil {
				reference.CommentID = comment.ID
				s.state.StaleReferences[len(s.state.StaleReferences)-1] = reference
				history := AnchorHistory{
					ID:               anchorHistoryKey(comment, incoming.Path, incoming.Line, revision.ID, reason, submission.ID),
					Path:             NormalizePath(incoming.Path),
					Line:             incoming.Line,
					EndLine:          incoming.EndLine,
					RevisionID:       revision.ID,
					CommitSHA:        revision.CommitSHA,
					Reason:           reason,
					Valid:            false,
					ArchivedAt:       now,
					Source:           source,
					ProcessingStatus: comment.Status,
					Lease:            leaseRef,
					Note:             note,
				}
				comment.AnchorHistory = append(comment.AnchorHistory, history)
				comment.UpdatedAt = now
				comment.LastSeenAt = submission.SubmittedAt
				s.attachExecutionTurnsLocked(comment, execution, incoming)
				s.markAffected(comment, affected, &affectedOrder, &execution)
			}
			continue
		}

		comment := s.findCommentByKeyLocked(submission.Repo, key)
		migrated := false
		var mapping *AnchorMapping
		if comment == nil {
			var matched bool
			comment, mapping, matched = s.matchAnchorLocked(submission.Repo, incoming, revision)
			if matched {
				migrated = true
				execution.MigratedCount++
				report.Migrated++
			}
		}

		if comment == nil {
			comment = s.newCommentLocked(submission, incoming, key, source, leaseRef, now)
			s.state.Comments = append(s.state.Comments, comment)
			execution.CreatedCount++
			report.Created++
		} else {
			comment.Occurrences++
			comment.LastSeenAt = submission.SubmittedAt
			execution.MergedCount++
			report.Merged++
			if migrated {
				s.archiveCurrentAnchorLocked(comment, mapping, source, comment.Status, leaseRef, now)
				comment.Anchor = s.newAnchorFromIncoming(incoming, revision, now)
				comment.Path = NormalizePath(incoming.Path)
				comment.Line = incoming.Line
				comment.EndLine = incoming.EndLine
				comment.DedupeKey = key
			}
			if incoming.Title != "" {
				comment.Title = incoming.Title
			}
			if incoming.Body != "" {
				comment.Body = incoming.Body
			}
			if incoming.Severity != "" {
				comment.Severity = incoming.Severity
			}
			if incoming.ID != "" && comment.ExternalID == "" {
				comment.ExternalID = incoming.ID
			}
			if comment.Status == "" {
				comment.Status = StatusOpen
			}
			if leaseRef != nil {
				comment.Lease = leaseRef
			}
			comment.UpdatedAt = now
		}

		comment.Sources = append(comment.Sources, source)
		s.attachExecutionTurnsLocked(comment, execution, incoming)
		for _, action := range incoming.Actions {
			action.CommentID = comment.ID
			action.Repo = submission.Repo
			duplicate, err := s.applyActionLocked(comment, action, execution.ID, version, &source, leaseRef, now)
			if err != nil {
				return nil, err
			}
			if duplicate {
				execution.DuplicateActionCount++
				report.DuplicateActions++
			}
		}
		s.markAffected(comment, affected, &affectedOrder, &execution)
	}

	for _, action := range submission.Actions {
		target, err := s.resolveActionTargetLocked(submission.Repo, action)
		if err != nil {
			return nil, err
		}
		duplicate, err := s.applyActionLocked(target, action, execution.ID, version, nil, leaseRef, now)
		if err != nil {
			return nil, err
		}
		if duplicate {
			execution.DuplicateActionCount++
			report.DuplicateActions++
		}
		s.markAffected(target, affected, &affectedOrder, &execution)
	}

	s.state.Executions = append(s.state.Executions, execution)
	s.state.SubmissionIDs = append(s.state.SubmissionIDs, submission.ID)
	s.recomputeStatsLocked(now)
	if err := s.saveLocked(); err != nil {
		return nil, err
	}

	report.Execution = execution
	report.StaleReferences = staleReferences
	report.AffectedCommentIDs = append([]string{}, execution.AffectedCommentIDs...)
	for _, id := range affectedOrder {
		report.Comments = append(report.Comments, cloneComment(affected[id]))
	}
	return report, nil
}

func (s *Service) markAffected(comment *Comment, affected map[string]*Comment, order *[]string, execution *ExecutionResult) {
	if _, ok := affected[comment.ID]; !ok {
		affected[comment.ID] = comment
		*order = append(*order, comment.ID)
		execution.AffectedCommentIDs = append(execution.AffectedCommentIDs, comment.ID)
	} else {
		affected[comment.ID] = comment
	}
}

func (s *Service) sourceRefLocked(submission Submission, incoming IncomingComment, revision Revision) SourceRef {
	if incoming.Source != nil {
		source := *incoming.Source
		if source.ReceivedAt.IsZero() {
			source.ReceivedAt = submission.SubmittedAt
		}
		if source.SubmissionID == "" {
			source.SubmissionID = submission.ID
		}
		return source
	}
	return SourceRef{
		Kind:         "local-mock-reviewer",
		SubmissionID: submission.ID,
		Round:        submission.Round,
		RevisionID:   revision.ID,
		CommitSHA:    revision.CommitSHA,
		Repo:         submission.Repo,
		Path:         NormalizePath(incoming.Path),
		Line:         incoming.Line,
		Reviewer:     firstNonEmpty(incoming.Reviewer, submission.Executor, "reviewer"),
		ReceivedAt:   submission.SubmittedAt,
	}
}

func (s *Service) newCommentLocked(submission Submission, incoming IncomingComment, key string, source SourceRef, lease *LeaseRef, now time.Time) *Comment {
	return &Comment{
		ID:                DeterministicID("c", key),
		ExternalID:        incoming.ID,
		Repo:              submission.Repo,
		DedupeKey:         key,
		OriginalDedupeKey: key,
		Path:              NormalizePath(incoming.Path),
		Line:              incoming.Line,
		EndLine:           incoming.EndLine,
		IssueType:         strings.TrimSpace(incoming.IssueType),
		SuggestedVersion:  strings.TrimSpace(incoming.SuggestedVersion),
		Title:             incoming.Title,
		Body:              incoming.Body,
		Severity:          incoming.Severity,
		Status:            StatusOpen,
		Occurrences:       1,
		Sources:           []SourceRef{},
		Conversation:      []Turn{},
		Anchor:            s.newAnchorFromIncoming(incoming, submission.Revision, now),
		AnchorHistory:     []AnchorHistory{},
		Actions:           []ActionRecord{},
		Lease:             lease,
		CreatedAt:         now,
		UpdatedAt:         now,
		LastSeenAt:        submission.SubmittedAt,
	}
}

func (s *Service) archiveCurrentAnchorLocked(comment *Comment, mapping *AnchorMapping, source SourceRef, status string, lease *LeaseRef, now time.Time) {
	if comment.Anchor == nil {
		return
	}
	old := comment.Anchor
	reason := "revision-migration"
	if mapping != nil && mapping.Reason != "" {
		reason = mapping.Reason
	}
	history := AnchorHistory{
		ID:               anchorHistoryKey(comment, old.Path, old.Line, old.RevisionID, reason, source.SubmissionID),
		Path:             old.Path,
		Line:             old.Line,
		EndLine:          old.EndLine,
		RevisionID:       old.RevisionID,
		CommitSHA:        old.CommitSHA,
		Reason:           reason,
		Valid:            false,
		ArchivedAt:       now,
		Source:           source,
		ProcessingStatus: status,
		Lease:            lease,
		Mapping:          mapping,
		Note:             "旧坐标已由新版本锚点替代，只保留在历史记录中",
	}
	comment.AnchorHistory = append(comment.AnchorHistory, history)
}

func (s *Service) attachExecutionTurnsLocked(comment *Comment, execution ExecutionResult, incoming IncomingComment) {
	existing := make(map[string]bool, len(comment.Conversation))
	for _, turn := range comment.Conversation {
		existing[turn.ID] = true
	}
	for _, turn := range execution.Turns {
		if len(turn.CommentIDs) > 0 &&
			!containsString(turn.CommentIDs, comment.ID) &&
			!containsString(turn.CommentIDs, comment.ExternalID) &&
			!containsString(turn.CommentIDs, incoming.ID) {
			continue
		}
		if existing[turn.ID] {
			continue
		}
		comment.Conversation = append(comment.Conversation, turn)
		existing[turn.ID] = true
	}
}

func (s *Service) reportFromExecutionLocked(execution *ExecutionResult) *ApplyReport {
	report := &ApplyReport{
		SubmissionID:       execution.SubmissionID,
		ExecutionID:        execution.ID,
		Version:            execution.Version,
		Repo:               execution.Repo,
		Received:           execution.ReceivedCount,
		Created:            execution.CreatedCount,
		Merged:             execution.MergedCount,
		Migrated:           execution.MigratedCount,
		Stale:              execution.StaleCount,
		DuplicateActions:   execution.DuplicateActionCount,
		AffectedCommentIDs: append([]string{}, execution.AffectedCommentIDs...),
		Execution:          *cloneViaJSON(execution),
	}
	for _, id := range execution.AffectedCommentIDs {
		if comment := s.commentByIDLocked(id); comment != nil {
			report.Comments = append(report.Comments, cloneComment(comment))
		}
	}
	for _, reference := range s.state.StaleReferences {
		if reference.SubmissionID == execution.SubmissionID {
			report.StaleReferences = append(report.StaleReferences, reference)
		}
	}
	return report
}
