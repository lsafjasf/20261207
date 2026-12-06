package migrate

import (
	"fmt"
)

// Rollback 处理已发布版本回退请求。回退不是直接恢复：必须重新读取本地 mock
// 构建结果完成校验、按候选状态重算发布版本约束，并确认所有受影响下游仓库；
// 任一条件不满足都不切换，保留当前版本，且把带证据的记录归档到 JSON。
func (s *Service) Rollback(req RollbackRequest) (*RollbackRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	started := s.clock()
	rec := &RollbackRecord{
		ID:                 NewID("rb"),
		RunID:              s.manifest.RunID,
		Request:            req,
		Operator:           req.Operator,
		Reason:             req.Reason,
		StartedAt:          started,
		ConstraintChecks:   []ConstraintCheck{},
		ConfirmationChecks: []ConfirmationCheck{},
		Blockers:           []Blocker{},
		Actions:            []ActionRecord{},
	}
	addAction := func(kind, status, message string, evidence map[string]any) {
		rec.Actions = append(rec.Actions, ActionRecord{
			Seq: len(rec.Actions) + 1, Kind: kind, Status: status,
			Message: message, At: s.clock(), Evidence: evidence,
		})
	}

	r, ok := s.graph.Repos[req.Repo]
	if !ok {
		return nil, fmt.Errorf("回退目标仓库不存在: %s", req.Repo)
	}
	current := s.state.Versions[req.Repo]
	rec.FromVersion = current
	rec.ToVersion = req.ToVersion
	if req.ToVersion == "" {
		return nil, fmt.Errorf("回退目标版本不能为空")
	}
	if req.ToVersion == current {
		return nil, fmt.Errorf("%s 当前已在 %s，无需回退", req.Repo, current)
	}

	targetRel := FindRelease(r, req.ToVersion)
	if targetRel == nil || !targetRel.Published {
		rec.Status = StatusRollbackRejected
		rec.Blockers = append(rec.Blockers, Blocker{
			Code: CodeRollbackPointMissing, Severity: "error", Repo: req.Repo, Subject: req.ToVersion,
			Message: fmt.Sprintf("回退目标 %s@%s 不是清单中的已发布版本，禁止回退", req.Repo, req.ToVersion),
		})
		addAction("rollback", "rejected", "目标版本未发布，拒绝回退", nil)
		rec.FinishedAt = s.clock()
		if _, err := s.arch.WriteRollback(rec); err != nil {
			return nil, err
		}
		return rec, nil
	}

	// 重新校验一：从本地 mock 读取回退目标版本的构建结果。
	build := s.builds.Lookup(req.Repo, req.ToVersion)
	rec.ReverifyBuild = build
	if build == nil {
		rec.Status = StatusRollbackRejected
		rec.Blockers = append(rec.Blockers, Blocker{
			Code: CodeRollbackReverifyFailed, Severity: "error", Repo: req.Repo, Subject: req.ToVersion,
			Message: fmt.Sprintf("本地 mock 缺少 %s@%s 的构建结果，回退重新校验失败", req.Repo, req.ToVersion),
		})
		addAction("reverify", "rejected", "缺少 mock 构建证据", nil)
		rec.FinishedAt = s.clock()
		_, err := s.arch.WriteRollback(rec)
		return rec, err
	}
	addAction("reverify", "ok",
		fmt.Sprintf("回退重新校验：读取 mock 构建 %s result=%s", build.BuildID, build.Result),
		map[string]any{"buildId": build.BuildID, "result": build.Result, "tests": build.Tests})
	if build.Result != BuildSuccess || (build.Tests != nil && build.Tests.Failed > 0) {
		reason := build.Error
		if reason == "" {
			reason = fmt.Sprintf("mock 构建结果 %s", build.Result)
		}
		rec.Status = StatusRollbackRejected
		rec.Blockers = append(rec.Blockers, Blocker{
			Code: CodeRollbackReverifyFailed, Severity: "error", Repo: req.Repo, Subject: req.ToVersion,
			Message:  fmt.Sprintf("回退目标 %s@%s 重新构建校验未通过：%s", req.Repo, req.ToVersion, reason),
			Evidence: build.BuildID,
		})
		addAction("reverify", "failed", "回退目标构建/测试失败，拒绝回退并保留 "+current,
			map[string]any{"buildId": build.BuildID, "reason": reason})
		rec.FinishedAt = s.clock()
		_, err := s.arch.WriteRollback(rec)
		return rec, err
	}

	// 重新校验二：在候选状态（本仓库变为目标版本）上重算发布版本约束，
	// 同时检查本仓库目标发布自身约束与所有直接下游当前生效发布的约束。
	candidate := make(map[string]string, len(s.state.Versions)+1)
	for k, v := range s.state.Versions {
		candidate[k] = v
	}
	candidate[req.Repo] = req.ToVersion
	checks := EvaluateConstraints(*r, *targetRel, candidate)
	for _, depID := range s.graph.DirectDependents(req.Repo) {
		dep := s.graph.Repos[depID]
		depCurrent := s.state.Versions[depID]
		if rel := FindRelease(dep, depCurrent); rel != nil {
			checks = append(checks, EvaluateConstraints(*dep, *rel, candidate)...)
		}
	}
	rec.ConstraintChecks = checks
	for _, cc := range checks {
		if !cc.Satisfied {
			rec.Blockers = append(rec.Blockers, Blocker{
				Code: CodeConstraintViolation, Severity: "error", Repo: req.Repo, Subject: cc.Repo,
				Message: fmt.Sprintf("回退后 %s@%s 要求 %s %s，候选实际为 %s", cc.Owner, cc.Version, cc.Repo, cc.Require, cc.Actual),
			})
		}
	}
	if hasBlockerCode(rec.Blockers, CodeConstraintViolation) {
		rec.Status = StatusRollbackHeld
		addAction("constraint", "blocked", "回退后版本约束不满足，保留当前版本 "+current,
			map[string]any{"checks": checks})
		rec.FinishedAt = s.clock()
		_, err := s.arch.WriteRollback(rec)
		return rec, err
	}
	addAction("constraint", "ok", "候选状态下发布版本约束全部满足", map[string]any{"checks": checks})

	// 重新校验三：受影响下游仓库必须确认该回退目标版本。
	confChecks := EvaluateConfirmationGate(s.graph, s.confs, req.Repo, req.ToVersion)
	rec.ConfirmationChecks = confChecks
	for _, cc := range confChecks {
		if !cc.Confirmed {
			rec.Blockers = append(rec.Blockers, Blocker{
				Code: CodeRollbackConfirmNeeded, Severity: "warning", Repo: req.Repo, Subject: cc.AffectedRepo,
				Message:  fmt.Sprintf("受影响仓库 %s 未确认 %s@%s 回退，保留当前版本 %s", cc.AffectedRepo, req.Repo, req.ToVersion, current),
				Evidence: "mock/confirmations.json",
			})
		}
	}
	if hasBlockerCode(rec.Blockers, CodeRollbackConfirmNeeded) {
		rec.Status = StatusRollbackHeld
		addAction("gate", "blocked", "受影响仓库未全部确认，保留当前版本 "+current,
			map[string]any{"confirmationChecks": confChecks})
		rec.FinishedAt = s.clock()
		path, err := s.arch.WriteRollback(rec)
		if err != nil {
			return rec, err
		}
		rec.ArchivePath = path
		return rec, nil
	}
	addAction("gate", "ok", fmt.Sprintf("%d 个受影响仓库已确认回退", len(confChecks)),
		map[string]any{"confirmationChecks": confChecks})

	// 全部重新校验通过：执行回退切换并持久化。
	s.state.Versions[req.Repo] = req.ToVersion
	if err := s.saveStateLocked(); err != nil {
		return nil, fmt.Errorf("回退后持久化状态失败: %w", err)
	}
	rec.Status = StatusRollbackSucceeded
	addAction("rollback", "succeeded",
		fmt.Sprintf("已回退 %s：%s -> %s（重新校验通过，证据构建 %s）", req.Repo, current, req.ToVersion, build.BuildID),
		map[string]any{"fromVersion": current, "toVersion": req.ToVersion, "buildId": build.BuildID})
	rec.FinishedAt = s.clock()
	path, err := s.arch.WriteRollback(rec)
	if err != nil {
		return rec, err
	}
	rec.ArchivePath = path
	return rec, nil
}
