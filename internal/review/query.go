package review

import (
	"fmt"
	"strings"
)

func (s *Service) ListComments(filter CommentFilter) []*Comment {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := []*Comment{}
	for _, comment := range s.state.Comments {
		if filter.Repo != "" && comment.Repo != filter.Repo {
			continue
		}
		if filter.Status != "" && comment.Status != filter.Status {
			continue
		}
		if filter.IssueType != "" && !strings.EqualFold(comment.IssueType, filter.IssueType) {
			continue
		}
		if filter.Assignee != "" && comment.Assignee != filter.Assignee {
			continue
		}
		if filter.Stale {
			hasStaleHistory := false
			for _, history := range comment.AnchorHistory {
				if history.Reason == "stale-reference" || !history.Valid {
					hasStaleHistory = true
					break
				}
			}
			if !hasStaleHistory {
				continue
			}
		}
		result = append(result, cloneComment(comment))
	}
	return result
}

func (s *Service) GetComment(id string) (*Comment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	comment := s.commentByIDLocked(id)
	if comment == nil {
		return nil, fmt.Errorf("%w: comment %s", ErrNotFound, id)
	}
	return cloneComment(comment), nil
}

func (s *Service) ListExecutions() []ExecutionResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]ExecutionResult{}, s.state.Executions...)
}

func (s *Service) ListRevisions() []Revision {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Revision{}, s.state.Revisions...)
}
