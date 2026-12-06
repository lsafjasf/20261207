package service

import (
	"fmt"

	"nlqsql/internal/audit"
	"nlqsql/internal/model"
	"nlqsql/internal/plan"
)

// EditSQL accepts a hand-edited SQL statement, re-plans and re-verifies it
// against the original intent and the current governed catalog.
func (s *Service) EditSQL(queryID, editedSQL string) (*model.Query, *model.Diff, error) {
	q, ok := s.store.GetQuery(queryID)
	if !ok {
		return nil, nil, fmt.Errorf("查询 %q 不存在", queryID)
	}
	before := *q
	before.Plans = append([]model.Plan(nil), q.Plans...)

	q.EditableSQL = editedSQL
	c := s.store.Catalog()
	plans := s.planner.Plan(c, q.Intent, editedSQL)
	q.Plans = plans
	q.SelectedPlan = plan.Cheapest(plans)
	q.CatalogHash = s.store.Hash()
	q.Verification = s.verifier.Verify(q, q.Roles)
	q.Status = model.StatusVerified
	if !q.Verification.Valid {
		q.Status = model.StatusDenied
		if q.Verification.Stale {
			q.Status = model.StatusStale
		}
	}
	s.store.SaveQuery(q)

	diff := s.auditor.DiffQueries(&before, q, "人工编辑可编辑查询")
	diff.Notes = append(diff.Notes, "SQL 已由人工修改并重新核验")
	_, _ = s.auditor.SaveQuery(q, diff)
	return q, diff, nil
}

// Execute runs the selected plan against the local mock executor and stores
// a result snapshot with version metadata for later diffing.
func (s *Service) Execute(queryID, planID string) (*model.Snapshot, *model.Diff, error) {
	q, ok := s.store.GetQuery(queryID)
	if !ok {
		return nil, nil, fmt.Errorf("查询 %q 不存在", queryID)
	}
	if !q.Verification.Valid {
		return nil, nil, fmt.Errorf("查询未通过核验（状态=%s），禁止执行", q.Status)
	}
	if planID == "" {
		planID = q.SelectedPlan
	}

	var chosen *model.Plan
	for i := range q.Plans {
		if q.Plans[i].ID == planID {
			chosen = &q.Plans[i]
		}
	}
	if chosen == nil {
		return nil, nil, fmt.Errorf("执行计划 %q 不存在", planID)
	}

	rows, took := mockExec(q, chosen)
	prior, hadPrior := s.store.LatestSnapshot(q.ID)
	snap := &model.Snapshot{
		SnapshotID:    audit.NewID("snap"),
		QueryID:       q.ID,
		PlanID:        chosen.ID,
		SQL:           chosen.SQL,
		SchemaVersion: q.SchemaVersion,
		Roles:         append([]string(nil), q.Roles...),
		Rows:          rows,
		RowCount:      len(rows),
		TookMillis:    took,
		CreatedAt:     model.NowUTC(),
	}
	s.store.SaveSnapshot(snap)

	var diff *model.Diff
	if hadPrior {
		diff = s.auditor.DiffSnapshots(prior, snap)
	}
	path, err := s.auditor.SaveSnapshot(snap, diff)
	if err != nil {
		return nil, nil, err
	}
	_ = path
	return snap, diff, nil
}
