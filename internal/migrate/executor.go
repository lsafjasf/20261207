package migrate

import (
	"fmt"
)

// Run 按批次顺序执行迁移：前驱批次出现失败/阻塞时，后继批次整体暂停；
// 每个仓库切换前建立回滚点，切换后以本地 mock 构建结果重新校验，
// 校验失败立即按回滚点恢复旧版本，保证不留下半升级状态。
func (s *Service) Run() (*Receipt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	plan := (&Planner{
		Manifest: s.manifest, Graph: s.graph, Builds: s.builds,
		Confirmations: s.confs, Clock: s.clock,
	}).Compute()
	if err := s.arch.WritePlan(plan); err != nil {
		return nil, fmt.Errorf("归档计划失败: %w", err)
	}

	receipt := &Receipt{
		ID:         NewID("rcpt"),
		RunID:      s.manifest.RunID,
		Title:      s.manifest.Title,
		StartedAt:  s.clock(),
		ArchiveDir: s.arch.Dir,
		Batches:    []*BatchRecord{},
		Blockers:   []Blocker{},
	}

	anyFailedBatch := false
	for _, bp := range plan.Batches {
		br := &BatchRecord{
			RunID:      s.manifest.RunID,
			BatchIndex: bp.Index,
			BatchID:    bp.BatchID,
			Layer:      bp.Layer,
			RepoIDs:    append([]string{}, bp.RepoIDs...),
			Status:     StatusBatchSucceeded,
			Records:    []*RepoRecord{},
			Blockers:   []Blocker{},
			StartedAt:  s.clock(),
		}
		rbArchive := &RollbackArchive{
			RunID: s.manifest.RunID, BatchIndex: bp.Index, BatchID: bp.BatchID,
			ArchivedAt: s.clock(), Points: []*RollbackPoint{},
		}

		if anyFailedBatch {
			// 部分仓库失败只暂停后继批次：不执行、不切换、保留各仓库当前版本。
			br.Status = StatusBatchPaused
			for _, id := range bp.RepoIDs {
				rec := s.pausedRecord(id, bp.Index)
				br.Records = append(br.Records, rec)
				br.Blockers = append(br.Blockers, rec.Blockers...)
			}
		} else {
			batchBlocked := false
			for _, id := range bp.RepoIDs {
				rec, point, err := s.executeRepo(id, bp.Index, plan)
				if err != nil {
					return nil, err
				}
				br.Records = append(br.Records, rec)
				rbArchive.Points = append(rbArchive.Points, point)
				if rec.Status != StatusRepoMigrated {
					batchBlocked = true
				}
				br.Blockers = append(br.Blockers, rec.Blockers...)
			}
			br.FinishedAt = s.clock()
			if batchBlocked {
				br.Status = StatusBatchFailed
				anyFailedBatch = true
			} else {
				br.Status = StatusBatchSucceeded
			}
		}

		if _, _, err := s.arch.WriteBatch(br, rbArchive); err != nil {
			return nil, fmt.Errorf("归档批次 %s 失败: %w", br.BatchID, err)
		}
		if err := s.saveStateLocked(); err != nil {
			return nil, fmt.Errorf("持久化状态失败: %w", err)
		}
		receipt.Batches = append(receipt.Batches, br)
		receipt.Blockers = append(receipt.Blockers, br.Blockers...)
	}

	receipt.FinishedAt = s.clock()
	receipt.Summary = summarizeReceipt(receipt)
	receipt.Status = finalReceiptStatus(receipt)
	if err := s.arch.WriteReceipt(receipt); err != nil {
		return nil, fmt.Errorf("归档回执失败: %w", err)
	}
	return receipt, nil
}

// executeRepo 执行单个仓库的事务式迁移，返回处理记录与回滚点。
func (s *Service) executeRepo(id string, batchIndex int, plan *Plan) (*RepoRecord, *RollbackPoint, error) {
	r := s.graph.Repos[id]
	current := s.state.Versions[id]
	target := r.TargetVersion
	started := s.clock()
	rec := &RepoRecord{
		RepoID: id, Name: r.Name, BatchIndex: batchIndex,
		FromVersion: current, TargetVersion: target, FinalVersion: current,
		Status: StatusRepoRetained, StartedAt: started, Actions: []ActionRecord{}, Blockers: []Blocker{},
	}
	addAction := func(kind, status, message string, evidence map[string]any) {
		rec.Actions = append(rec.Actions, ActionRecord{
			Seq: len(rec.Actions) + 1, Kind: kind, Status: status,
			Message: message, At: s.clock(), Evidence: evidence,
		})
	}

	point := &RollbackPoint{
		ID: NewID("rbpt"), BatchIndex: batchIndex, Repo: id, Name: r.Name,
		FromVersion: current, ToVersion: target, CreatedAt: started,
		StateSnapshot: s.snapshotStateLocked(),
	}
	rec.RollbackPointID = point.ID
	addAction("snapshot", "ok",
		fmt.Sprintf("建立回滚点 %s：%s -> %s", point.ID, current, target),
		map[string]any{"rollbackPointId": point.ID, "snapshotSize": len(point.StateSnapshot)})

	// 闸门一：目标版本必须是已发布版本。
	targetRel := FindRelease(r, target)
	if targetRel == nil || !targetRel.Published {
		rec.Blockers = append(rec.Blockers, Blocker{
			Code: CodeUnpublishedRelease, Severity: "error", Batch: batchIndex, Repo: id,
			Subject: target, Message: fmt.Sprintf("目标版本 %s 未发布，拒绝切换", target),
		})
		addAction("gate", "blocked", "目标版本未发布，保留当前版本", nil)
		rec.FinishedAt = s.clock()
		return rec, point, nil
	}

	// 闸门二：所有直接受影响下游仓库均已确认目标版本。
	confirmChecks := EvaluateConfirmationGate(s.graph, s.confs, id, target)
	unconfirmed := []ConfirmationCheck{}
	for _, cc := range confirmChecks {
		if !cc.Confirmed {
			unconfirmed = append(unconfirmed, cc)
			rec.Blockers = append(rec.Blockers, Blocker{
				Code: CodeUnconfirmedAffected, Severity: "warning", Batch: batchIndex, Repo: id,
				Subject:  cc.AffectedRepo,
				Message:  fmt.Sprintf("受影响仓库 %s 未确认 %s@%s", cc.AffectedRepo, id, target),
				Evidence: "mock/confirmations.json",
			})
		}
	}
	if len(unconfirmed) > 0 {
		addAction("gate", "blocked",
			fmt.Sprintf("%d 个受影响仓库未确认，保留 %s", len(unconfirmed), current),
			map[string]any{"unconfirmed": confirmSubjects(unconfirmed)})
		rec.FinishedAt = s.clock()
		return rec, point, nil
	}
	addAction("gate", "ok", fmt.Sprintf("%d 个受影响仓库全部确认", len(confirmChecks)),
		map[string]any{"confirmations": confirmChecks})

	// 闸门三：目标发布版本的仓库依赖约束在当前生效版本上全部满足。
	constraintChecks := EvaluateConstraints(*r, *targetRel, s.state.Versions)
	for _, cc := range constraintChecks {
		if !cc.Satisfied {
			rec.Blockers = append(rec.Blockers, Blocker{
				Code: CodeConstraintViolation, Severity: "error", Batch: batchIndex, Repo: id,
				Subject: cc.Repo,
				Message: fmt.Sprintf("%s@%s 要求 %s %s，当前为 %s", id, target, cc.Repo, cc.Require, cc.Actual),
			})
		}
	}
	if hasBlockerCode(rec.Blockers, CodeConstraintViolation) {
		addAction("constraint", "blocked", "发布版本约束不满足，保留当前版本",
			map[string]any{"checks": constraintChecks})
		rec.FinishedAt = s.clock()
		return rec, point, nil
	}
	addAction("constraint", "ok", "发布版本依赖约束全部满足",
		map[string]any{"checks": constraintChecks})

	// 执行切换（状态原子更新并立即落盘）。
	s.state.Versions[id] = target
	point.Applied = true
	addAction("apply", "ok", fmt.Sprintf("切换生效版本 %s -> %s", current, target),
		map[string]any{"fromVersion": current, "toVersion": target})
	if err := s.saveStateLocked(); err != nil {
		return nil, point, fmt.Errorf("切换后持久化状态失败: %w", err)
	}

	// 切换后从本地 mock 读取构建结果并重新校验。
	build := s.builds.Lookup(id, target)
	rec.Build = build
	if build == nil {
		rec.Blockers = append(rec.Blockers, Blocker{
			Code: CodeBuildMissing, Severity: "error", Batch: batchIndex, Repo: id,
			Subject: target, Message: fmt.Sprintf("本地 mock 缺少 %s@%s 构建结果，按回滚点恢复", id, target),
		})
		if err := s.restorePointLocked(point, "mock 构建结果缺失", "build-index"); err != nil {
			return nil, point, err
		}
		rec.Status = StatusRepoRolledBack
		rec.FinalVersion = current
		addAction("rollback", "restored", fmt.Sprintf("无构建证据，已恢复 %s", current),
			map[string]any{"rollbackPointId": point.ID})
		rec.FinishedAt = s.clock()
		return rec, point, nil
	}
	addAction("build-evidence", "ok",
		fmt.Sprintf("读取本地 mock 构建 %s：result=%s，耗时 %dms", build.BuildID, build.Result, build.DurationMS),
		map[string]any{
			"buildId": build.BuildID, "source": build.Source, "result": build.Result,
			"durationMs": build.DurationMS, "checksum": build.Checksum,
			"tests": build.Tests, "evidence": build.Evidence,
		})

	buildOK := build.Result == BuildSuccess && (build.Tests == nil || build.Tests.Failed == 0)
	if !buildOK {
		reason := build.Error
		if reason == "" {
			reason = fmt.Sprintf("mock 构建结果 %s", build.Result)
		}
		rec.Blockers = append(rec.Blockers, Blocker{
			Code: CodeBuildFailed, Severity: "error", Batch: batchIndex, Repo: id,
			Subject: target, Message: reason, Evidence: build.BuildID,
		})
		if err := s.restorePointLocked(point, reason, build.BuildID); err != nil {
			return nil, point, err
		}
		rec.Status = StatusRepoRolledBack
		rec.FinalVersion = current
		addAction("rollback", "restored",
			fmt.Sprintf("构建/测试校验失败，按回滚点 %s 恢复旧版本 %s", point.ID, current),
			map[string]any{"rollbackPointId": point.ID, "buildId": build.BuildID, "reason": reason})
		rec.FinishedAt = s.clock()
		return rec, point, nil
	}

	rec.Status = StatusRepoMigrated
	rec.FinalVersion = target
	testMsg := "无测试摘要"
	if build.Tests != nil {
		testMsg = fmt.Sprintf("测试 %d/%d 通过（跳过 %d）", build.Tests.Passed, build.Tests.Total, build.Tests.Skipped)
	}
	addAction("verify", "ok", "构建证据校验通过："+testMsg,
		map[string]any{"buildId": build.BuildID, "checksum": build.Checksum})
	rec.FinishedAt = s.clock()
	return rec, point, nil
}

// restorePointLocked 按回滚点把仓库恢复到 FromVersion，并记录恢复证据。
func (s *Service) restorePointLocked(p *RollbackPoint, reason, evidence string) error {
	s.state.Versions[p.Repo] = p.FromVersion
	now := s.clock()
	p.Restored = true
	p.RestoredAt = &now
	p.RestoreReason = reason
	p.RestoreEvidence = evidence
	return s.saveStateLocked()
}

func (s *Service) pausedRecord(id string, batchIndex int) *RepoRecord {
	r := s.graph.Repos[id]
	current := s.state.Versions[id]
	now := s.clock()
	rec := &RepoRecord{
		RepoID: id, Name: r.Name, BatchIndex: batchIndex,
		FromVersion: current, TargetVersion: r.TargetVersion, FinalVersion: current,
		Status: StatusRepoPaused, StartedAt: now, FinishedAt: now,
		Actions: []ActionRecord{{
			Seq: 1, Kind: "pause", Status: "paused", At: now,
			Message: "前驱批次存在失败/阻塞，本批次暂停执行，保留当前版本",
		}},
		Blockers: []Blocker{{
			Code: CodePredecessorBatchFailed, Severity: "error",
			Batch: batchIndex, Repo: id,
			Message: "依赖顺序要求前驱批次全部成功；前驱批次失败，后继批次暂停",
		}},
	}
	return rec
}

func summarizeReceipt(r *Receipt) ReceiptSummary {
	sum := ReceiptSummary{Repositories: len(r.PlanRepos()), Batches: len(r.Batches), Blockers: len(r.Blockers)}
	for _, b := range r.Batches {
		switch b.Status {
		case StatusBatchSucceeded:
			sum.BatchesSucceeded++
		case StatusBatchFailed:
			sum.BatchesFailed++
		case StatusBatchPaused:
			sum.BatchesPaused++
		}
		for _, rec := range b.Records {
			switch rec.Status {
			case StatusRepoMigrated:
				sum.Migrated++
			case StatusRepoRolledBack:
				sum.RolledBack++
			case StatusRepoRetained:
				sum.Retained++
			case StatusRepoPaused:
				sum.Paused++
			}
		}
	}
	return sum
}

// PlanRepos 返回回执覆盖的仓库 ID 列表（用于摘要计数）。
func (r *Receipt) PlanRepos() []string {
	seen := map[string]bool{}
	var out []string
	for _, b := range r.Batches {
		for _, id := range b.RepoIDs {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}

func finalReceiptStatus(r *Receipt) string {
	if r.Summary.BatchesFailed == 0 && r.Summary.BatchesPaused == 0 {
		return "succeeded"
	}
	if r.Summary.BatchesSucceeded > 0 {
		return "partial"
	}
	return "failed"
}

func hasBlockerCode(blockers []Blocker, code string) bool {
	for _, b := range blockers {
		if b.Code == code {
			return true
		}
	}
	return false
}

func confirmSubjects(checks []ConfirmationCheck) []string {
	out := make([]string, 0, len(checks))
	for _, c := range checks {
		out = append(out, c.AffectedRepo)
	}
	return out
}
