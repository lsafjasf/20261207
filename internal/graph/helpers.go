package graph

import (
	"errors"
	"fmt"
	"time"

	"reviewbatch/internal/domain"
	"reviewbatch/internal/mock"
)

var errUnknown = errors.New("record not found")

func patchIDOf(mc *mock.MockCommit) string {
	return mock.PatchID(*mc)
}

// archiveAdjustment appends an audit record and stamps a running adjustment id.
func (s *Service) archiveAdjustment(kind domain.AdjustmentKind, commitID int, payload map[string]any, source string) {
	id := fmt.Sprintf("adj-%d-%s-%d", time.Now().UnixNano(), kind, commitID)
	s.state.Adjustments = append(s.state.Adjustments, &domain.ManualAdjustment{
		ID:        id,
		Kind:      kind,
		CommitID:  commitID,
		Payload:   payload,
		Source:    source,
		CreatedAt: s.now(),
	})
}

// archiveRollback stores the snapshot required to audit a single-commit revert.
func (s *Service) archiveRollback(batchNo, commitID int, before *domain.CommitNode, source string) {
	id := fmt.Sprintf("rb-%d-%d-%d", batchNo, commitID, time.Now().UnixNano())
	snapshot := *before
	s.state.Rollbacks = append(s.state.Rollbacks, &domain.RollbackPoint{
		ID:        id,
		BatchNo:   batchNo,
		CommitID:  commitID,
		SHA:       before.SHA,
		PatchID:   before.PatchID,
		Status:    before.Status,
		Snapshot:  &snapshot,
		Source:    source,
		CreatedAt: s.now(),
	})
}
