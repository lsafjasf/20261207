package review

import (
	"fmt"
	"strings"
	"time"
)

func validateAction(action Action) error {
	if strings.TrimSpace(action.Type) == "" {
		return fmt.Errorf("%w: action type is required", ErrInvalid)
	}
	switch action.Type {
	case "resolve", "reopen", "assign", "note":
	default:
		return fmt.Errorf("%w: unsupported action type %q", ErrInvalid, action.Type)
	}
	if action.Type == "assign" && strings.TrimSpace(action.Assignee) == "" {
		return fmt.Errorf("%w: assign action requires assignee", ErrInvalid)
	}
	return nil
}

func (s *Service) ResolveActionTarget(repo string, action Action) (*Comment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.resolveActionTargetLocked(repo, action)
}

func (s *Service) resolveActionTargetLocked(repo string, action Action) (*Comment, error) {
	if action.CommentID != "" {
		comment := s.commentByIDLocked(action.CommentID)
		if comment == nil {
			return nil, fmt.Errorf("%w: comment %s", ErrNotFound, action.CommentID)
		}
		return comment, nil
	}
	if action.ExternalID != "" {
		for _, comment := range s.state.Comments {
			if comment.ExternalID == action.ExternalID {
				return comment, nil
			}
		}
		return nil, fmt.Errorf("%w: external comment %s", ErrNotFound, action.ExternalID)
	}
	if action.DedupeKey != "" {
		if comment := s.findCommentByKeyLocked(repo, action.DedupeKey); comment != nil {
			return comment, nil
		}
		for _, comment := range s.state.Comments {
			if comment.OriginalDedupeKey == action.DedupeKey {
				return comment, nil
			}
		}
	}
	if strings.TrimSpace(action.Path) != "" && action.Line > 0 && strings.TrimSpace(action.IssueType) != "" && strings.TrimSpace(action.SuggestedVersion) != "" {
		key := DedupeKey(repo, action.Path, action.Line, action.IssueType, action.SuggestedVersion)
		if comment := s.findCommentByKeyLocked(repo, key); comment != nil {
			return comment, nil
		}
		if comment := s.findStaleCommentLocked(repo, IncomingComment{Path: action.Path, Line: action.Line, IssueType: action.IssueType, SuggestedVersion: action.SuggestedVersion}, key); comment != nil {
			return comment, nil
		}
	}
	return nil, fmt.Errorf("%w: action target not found", ErrNotFound)
}

func (s *Service) ApplyAction(action Action) (*Comment, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := validateAction(action); err != nil {
		return nil, false, err
	}
	target, err := s.resolveActionTargetLocked(action.Repo, action)
	if err != nil {
		return nil, false, err
	}
	duplicate, err := s.applyActionLocked(target, action, "", SchemaVersion, nil, nil, s.now().UTC())
	if err != nil {
		return nil, false, err
	}
	s.recomputeStatsLocked(s.now().UTC())
	if err := s.saveLocked(); err != nil {
		return nil, duplicate, err
	}
	return cloneComment(target), duplicate, nil
}

// applyActionLocked records a deduplicated action and applies its state change.
// Stable action IDs make repeated submissions replay the same audit event once.
func (s *Service) applyActionLocked(comment *Comment, action Action, executionID, version string, source *SourceRef, lease *LeaseRef, now time.Time) (bool, error) {
	if err := validateAction(action); err != nil {
		return false, err
	}
	if action.ID == "" {
		action.ID = RandomID("act")
	}
	if action.At.IsZero() {
		action.At = now
	} else {
		action.At = action.At.UTC()
	}
	if strings.TrimSpace(action.Actor) == "" {
		action.Actor = "review-service"
	}

	for i := range comment.Actions {
		if comment.Actions[i].ID == action.ID {
			s.applyActionStateLocked(comment, action, now, lease)
			return true, nil
		}
	}

	fingerprint := actionFingerprint(comment.ID, action.Type, action.Assignee)
	if duplicate := semanticDuplicateAction(comment, action, fingerprint); duplicate != nil {
		s.applyActionStateLocked(comment, action, now, lease)
		duplicate.DuplicateOccurrences++
		if source != nil {
			duplicate.Sources = append(duplicate.Sources, *source)
		}
		return true, nil
	}

	record := ActionRecord{
		ID:          action.ID,
		Fingerprint: fingerprint,
		Type:        action.Type,
		Actor:       action.Actor,
		At:          action.At,
		Assignee:    action.Assignee,
		Note:        action.Note,
		Sources:     []SourceRef{},
	}
	if source != nil {
		record.Sources = []SourceRef{*source}
	}
	comment.Actions = append(comment.Actions, record)
	s.applyActionStateLocked(comment, action, now, lease)

	turn := Turn{
		ID:          "turn-" + action.ID,
		ExecutionID: executionID,
		Version:     version,
		Role:        "system",
		Author:      action.Actor,
		At:          action.At,
		Kind:        "action:" + action.Type,
		Content:     actionContent(action),
		Metadata:    map[string]string{"action_id": action.ID, "action_type": action.Type},
	}
	comment.Conversation = append(comment.Conversation, normalizeTurn(turn, executionID, version, now))
	return false, nil
}

func semanticDuplicateAction(comment *Comment, action Action, fingerprint string) *ActionRecord {
	for i := range comment.Actions {
		record := &comment.Actions[i]
		if record.Fingerprint != fingerprint {
			continue
		}
		switch action.Type {
		case "resolve":
			if comment.Status == StatusResolved {
				return record
			}
		case "reopen":
			if comment.Status == StatusReopened {
				return record
			}
		case "assign":
			if comment.Assignee == strings.TrimSpace(action.Assignee) {
				return record
			}
		}
	}
	return nil
}

func (s *Service) applyActionStateLocked(comment *Comment, action Action, now time.Time, lease *LeaseRef) {
	switch action.Type {
	case "resolve":
		comment.Status = StatusResolved
	case "reopen":
		comment.Status = StatusReopened
	case "assign":
		comment.Assignee = strings.TrimSpace(action.Assignee)
	case "note":
	}
	comment.UpdatedAt = now
	if lease != nil {
		comment.Lease = lease
	}
}

func actionContent(action Action) string {
	switch action.Type {
	case "resolve":
		return fmt.Sprintf("%s 将评论标记为已解决", action.Actor)
	case "reopen":
		return fmt.Sprintf("%s 重新打开评论：%s", action.Actor, action.Note)
	case "assign":
		return fmt.Sprintf("%s 将责任人设置为 %s", action.Actor, action.Assignee)
	default:
		return action.Note
	}
}
