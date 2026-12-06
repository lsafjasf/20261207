package review

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

type Service struct {
	mu    sync.Mutex
	store *Store
	state *Snapshot
	now   func() time.Time
}

func NewService(store *Store) (*Service, error) {
	if store == nil {
		store = NewStore("data/reviewdedupe.json")
	}
	snapshot, err := store.Load()
	if err != nil {
		return nil, err
	}
	if snapshot.GeneratedAt.IsZero() {
		snapshot.GeneratedAt = timeNow()
	}
	return &Service{store: store, state: snapshot, now: time.Now}, nil
}

func NewMemoryService() *Service {
	return &Service{store: NewStore(""), state: NewSnapshot(), now: time.Now}
}

func (s *Service) SetClock(now func() time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if now != nil {
		s.now = now
	}
}

func (s *Service) StorePath() string {
	return s.store.Path
}

func cloneViaJSON[T any](in *T) *T {
	if in == nil {
		return nil
	}
	data, err := json.Marshal(in)
	if err != nil {
		panic(err)
	}
	var out T
	if err := json.Unmarshal(data, &out); err != nil {
		panic(err)
	}
	return &out
}

func cloneComment(comment *Comment) *Comment {
	return cloneViaJSON(comment)
}

func (s *Service) Snapshot() *Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneViaJSON(s.state)
}

func (s *Service) WriteSnapshotFile(path string) error {
	snapshot := s.Snapshot()
	return NewStore(path).Save(snapshot)
}

func (s *Service) recomputeStatsLocked(now time.Time) {
	stats := Stats{}
	stats.Comments = len(s.state.Comments)
	for _, comment := range s.state.Comments {
		switch comment.Status {
		case StatusResolved:
			stats.Resolved++
		case StatusReopened:
			stats.Reopened++
		default:
			stats.Open++
		}
		if comment.Occurrences > 1 {
			stats.MergedOccurrences += comment.Occurrences - 1
		}
		stats.AnchorHistoryRecords += len(comment.AnchorHistory)
	}
	stats.Executions = len(s.state.Executions)
	stats.StaleReferences = len(s.state.StaleReferences)
	for _, lease := range s.state.Leases {
		if lease.Status == "active" && lease.ExpiresAt.After(now) {
			stats.ActiveLeases++
		}
	}
	s.state.Stats = stats
	s.state.GeneratedAt = now
}

func (s *Service) commentByIDLocked(id string) *Comment {
	for _, comment := range s.state.Comments {
		if comment.ID == id {
			return comment
		}
	}
	return nil
}

func (s *Service) findCommentByKeyLocked(repo, key string) *Comment {
	for _, comment := range s.state.Comments {
		if comment.Repo == repo && comment.DedupeKey == key {
			return comment
		}
	}
	return nil
}

func (s *Service) findStaleCommentLocked(repo string, incoming IncomingComment, key string) *Comment {
	for _, comment := range s.state.Comments {
		if comment.Repo != repo {
			continue
		}
		if comment.OriginalDedupeKey == key || comment.DedupeKey == key {
			return comment
		}
		oldPath := NormalizePath(incoming.Path)
		for _, history := range comment.AnchorHistory {
			if NormalizePath(history.Path) == oldPath && history.Line == incoming.Line {
				return comment
			}
		}
		if comment.Anchor != nil && NormalizePath(comment.Anchor.Path) == oldPath && comment.Anchor.Line == incoming.Line {
			return comment
		}
	}
	return nil
}

func (s *Service) matchAnchorLocked(repo string, incoming IncomingComment, revision Revision) (*Comment, *AnchorMapping, bool) {
	targetPath := NormalizePath(incoming.Path)
	for _, comment := range s.state.Comments {
		if comment.Repo != repo || comment.Anchor == nil {
			continue
		}
		mapped, mapping, ok := MapAnchorAlong(
			s.state.Revisions,
			comment.Anchor.RevisionID,
			*comment.Anchor,
			revision.ID,
		)
		if !ok || mapping == nil {
			continue
		}
		if NormalizePath(mapped.Path) == targetPath && mapped.Line == incoming.Line {
			return comment, mapping, true
		}
	}
	return nil, nil, false
}

func (s *Service) executionBySubmissionLocked(submissionID string) *ExecutionResult {
	for i := range s.state.Executions {
		if s.state.Executions[i].SubmissionID == submissionID {
			return &s.state.Executions[i]
		}
	}
	return nil
}

func (s *Service) upsertRevisionLocked(revision Revision) {
	for i := range s.state.Revisions {
		if s.state.Revisions[i].ID == revision.ID {
			existing := s.state.Revisions[i]
			if revision.Order == 0 {
				revision.Order = existing.Order
			}
			if revision.ParentSHA == "" {
				revision.ParentSHA = existing.ParentSHA
			}
			if revision.Message == "" {
				revision.Message = existing.Message
			}
			if len(revision.Renames) == 0 {
				revision.Renames = existing.Renames
			}
			if len(revision.Mappings) == 0 {
				revision.Mappings = existing.Mappings
			}
			if len(revision.Files) == 0 {
				revision.Files = existing.Files
			}
			revision.ForcePush = revision.ForcePush || existing.ForcePush
			if revision.CreatedAt.IsZero() {
				revision.CreatedAt = existing.CreatedAt
			}
			s.state.Revisions[i] = revision
			return
		}
	}
	if revision.Order == 0 {
		revision.Order = len(s.state.Revisions) + 1
	}
	s.state.Revisions = append(s.state.Revisions, revision)
}

func (s *Service) newAnchorFromIncoming(incoming IncomingComment, revision Revision, now time.Time) *Anchor {
	return &Anchor{
		Path:       NormalizePath(incoming.Path),
		Line:       incoming.Line,
		EndLine:    incoming.EndLine,
		RevisionID: revision.ID,
		CommitSHA:  revision.CommitSHA,
		Valid:      true,
		Context:    incoming.ContextLine,
		UpdatedAt:  now,
	}
}

func normalizeTurn(turn Turn, executionID, version string, now time.Time) Turn {
	if turn.ID == "" {
		turn.ID = DeterministicID("turn", executionID, turn.Role, turn.Content, now.Format(time.RFC3339Nano))
	}
	if turn.ExecutionID == "" {
		turn.ExecutionID = executionID
	}
	if turn.Version == "" {
		turn.Version = version
	}
	if turn.At.IsZero() {
		turn.At = now
	} else {
		turn.At = turn.At.UTC()
	}
	if turn.Metadata == nil {
		turn.Metadata = map[string]string{}
	}
	return turn
}

func validateIncomingComment(comment IncomingComment) error {
	if strings.TrimSpace(comment.Path) == "" {
		return fmt.Errorf("%w: comment path is required", ErrInvalid)
	}
	if comment.Line <= 0 {
		return fmt.Errorf("%w: comment line must be positive", ErrInvalid)
	}
	if strings.TrimSpace(comment.IssueType) == "" {
		return fmt.Errorf("%w: issue type is required", ErrInvalid)
	}
	if strings.TrimSpace(comment.SuggestedVersion) == "" {
		return fmt.Errorf("%w: suggested version is required", ErrInvalid)
	}
	return nil
}
