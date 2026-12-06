package memory

import (
	"crypto/subtle"
	"fmt"
)

// PrepareOperation validates a requested split/merge/promote/conflict
// resolution and returns a staged plan with a one-time confirmation token.
// Nothing in the memory set is mutated.
func (s *Service) PrepareOperation(req OperationRequest) (*OperationPlan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.clock()
	preview, err := s.buildPreviewLocked(req)
	if err != nil {
		return nil, err
	}
	plan := OperationPlan{
		ID:        nextID("op", operationIDs(s.operations)),
		Type:      req.Type,
		Status:    OpStatusPending,
		Token:     randomToken(),
		Actor:     req.Actor,
		Request:   req,
		Preview:   *preview,
		CreatedAt: now,
		ExpiresAt: now.Add(confirmationTTL),
	}
	s.operations = append(s.operations, plan)
	s.appendHistoryLocked(HistoryEntry{
		Type:        "operation_prepared",
		OperationID: plan.ID,
		Summary:     "操作已创建待逐步确认: " + preview.Title,
	})
	if err := s.saveOperationsLocked(); err != nil {
		return nil, err
	}
	if err := s.saveHistoryLocked(); err != nil {
		return nil, err
	}
	cp := plan
	return &cp, nil
}

// ConfirmOperation checks the token and applies the staged plan exactly once.
// Confirming an already applied plan with the correct token returns the same
// result (idempotent replay safety).
func (s *Service) ConfirmOperation(id, token string) (*OperationPlan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	plan := s.findOperationLocked(id)
	if plan == nil {
		return nil, NewDomainError(CodeOperationNotFound, "操作不存在: "+id)
	}
	if plan.Status == OpStatusApplied {
		if subtle.ConstantTimeCompare([]byte(token), []byte(plan.Token)) != 1 {
			return nil, NewDomainError(CodeBadToken, "确认令牌不匹配")
		}
		cp := *plan
		return &cp, nil
	}
	if plan.Status == OpStatusCanceled {
		return nil, NewDomainError(CodeOperationState, "操作已取消: "+id)
	}
	if plan.Status == OpStatusExpired || s.clock().After(plan.ExpiresAt) {
		if plan.Status != OpStatusExpired {
			plan.Status = OpStatusExpired
			_ = s.saveOperationsLocked()
		}
		return nil, NewDomainError(CodeOperationExpired, "操作确认已过期，请重新准备: "+id)
	}
	if subtle.ConstantTimeCompare([]byte(token), []byte(plan.Token)) != 1 {
		return nil, NewDomainError(CodeBadToken, "确认令牌不匹配")
	}

	result, err := s.applyOperationLocked(plan)
	if err != nil {
		return nil, err
	}
	appliedAt := s.clock()
	plan.Status = OpStatusApplied
	plan.AppliedAt = &appliedAt
	plan.Result = result

	s.appendHistoryLocked(HistoryEntry{
		Type:        "operation_applied",
		OperationID: plan.ID,
		Summary:     "操作已确认并应用: " + plan.Preview.Title + " — " + result.Detail,
	})
	if err := s.saveMemoriesLocked(); err != nil {
		return nil, err
	}
	if err := s.saveConflictsLocked(); err != nil {
		return nil, err
	}
	if err := s.saveOperationsLocked(); err != nil {
		return nil, err
	}
	if err := s.saveHistoryLocked(); err != nil {
		return nil, err
	}
	cp := *plan
	return &cp, nil
}

// CancelOperation discards a pending plan.
func (s *Service) CancelOperation(id string) (*OperationPlan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	plan := s.findOperationLocked(id)
	if plan == nil {
		return nil, NewDomainError(CodeOperationNotFound, "操作不存在: "+id)
	}
	if plan.Status == OpStatusApplied {
		return nil, NewDomainError(CodeOperationState, "操作已应用，不能取消: "+id)
	}
	if plan.Status == OpStatusCanceled {
		cp := *plan
		return &cp, nil
	}
	canceledAt := s.clock()
	plan.Status = OpStatusCanceled
	plan.CanceledAt = &canceledAt
	s.appendHistoryLocked(HistoryEntry{
		Type:        "operation_canceled",
		OperationID: plan.ID,
		Summary:     "操作已取消: " + plan.Preview.Title,
	})
	if err := s.saveOperationsLocked(); err != nil {
		return nil, err
	}
	if err := s.saveHistoryLocked(); err != nil {
		return nil, err
	}
	cp := *plan
	return &cp, nil
}

func operationIDs(plans []OperationPlan) []string {
	ids := make([]string, 0, len(plans))
	for _, p := range plans {
		ids = append(ids, p.ID)
	}
	return ids
}

// buildPreviewLocked validates the request and computes the non-mutating
// preview shown to the operator at the confirmation step.
func (s *Service) buildPreviewLocked(req OperationRequest) (*OperationPreview, error) {
	switch req.Type {
	case OpMerge:
		return s.previewMergeLocked(req)
	case OpSplit:
		return s.previewSplitLocked(req)
	case OpPromote:
		return s.previewPromoteLocked(req)
	case OpResolveConflict:
		return s.previewResolveConflictLocked(req)
	default:
		return nil, NewDomainError(CodeInvalidInput, "未知操作类型: "+string(req.Type))
	}
}

func (s *Service) previewMergeLocked(req OperationRequest) (*OperationPreview, error) {
	if len(req.MemoryIDs) < 2 {
		return nil, NewDomainError(CodeInvalidInput, "合并至少需要两条记忆")
	}
	kind := Kind("")
	lines := []string{}
	for _, id := range req.MemoryIDs {
		m := s.findMemoryLocked(id)
		if m == nil {
			return nil, NewDomainError(CodeMemoryNotFound, "记忆不存在: "+id)
		}
		if m.Status != StatusActive {
			return nil, NewDomainError(CodeOperationState, "只能合并 active 记忆，"+id+" 当前状态为 "+string(m.Status))
		}
		if kind == "" {
			kind = m.Kind
		} else if m.Kind != kind {
			return nil, NewDomainError(CodeKindMismatch, fmt.Sprintf("合并不允许跨类型：%s 是 %s，而 %s 是 %s", req.MemoryIDs[0], kind, id, m.Kind))
		}
		lines = append(lines, fmt.Sprintf("  - [%s] %s", m.ID, m.Text))
	}
	canonical := NormalizeText(req.CanonicalText)
	if canonical == "" {
		canonical = s.findMemoryLocked(req.MemoryIDs[0]).Text
	}
	lines = append(lines, "合并后规范文本："+canonical)
	return &OperationPreview{
		Title:       fmt.Sprintf("合并 %d 条 %s 记忆", len(req.MemoryIDs), kind),
		Lines:       lines,
		AffectedIDs: append([]string(nil), req.MemoryIDs...),
	}, nil
}

func (s *Service) previewSplitLocked(req OperationRequest) (*OperationPreview, error) {
	m := s.findMemoryLocked(req.MemoryID)
	if m == nil {
		return nil, NewDomainError(CodeMemoryNotFound, "记忆不存在: "+req.MemoryID)
	}
	if m.Status != StatusActive {
		return nil, NewDomainError(CodeOperationState, "只能拆分 active 记忆，"+m.ID+" 当前状态为 "+string(m.Status))
	}
	if len(req.Parts) < 2 {
		return nil, NewDomainError(CodeInvalidInput, "拆分至少需要两个片段")
	}
	kind := m.Kind
	lines := []string{fmt.Sprintf("原记忆 [%s]（%s）：%s", m.ID, m.Kind, m.Text)}
	for i, part := range req.Parts {
		text := NormalizeText(part.Text)
		if text == "" {
			return nil, NewDomainError(CodeInvalidInput, fmt.Sprintf("第 %d 个拆分片段文本为空", i+1))
		}
		pk := part.Kind
		if pk == "" {
			pk = m.Kind
		}
		if !pk.Valid() {
			return nil, NewDomainError(CodeInvalidInput, "拆分片段类型非法: "+string(part.Kind))
		}
		if pk != kind {
			return nil, NewDomainError(CodeKindMismatch, "一次拆分的所有片段必须与原记忆同类型，避免事实/偏好/任务混装")
		}
		lines = append(lines, fmt.Sprintf("  + 片段 %d（%s）：%s", i+1, pk, text))
	}
	return &OperationPreview{
		Title:       fmt.Sprintf("拆分记忆 %s 为 %d 条", m.ID, len(req.Parts)),
		Lines:       lines,
		AffectedIDs: []string{m.ID},
	}, nil
}

func (s *Service) previewPromoteLocked(req OperationRequest) (*OperationPreview, error) {
	m := s.findMemoryLocked(req.MemoryID)
	if m == nil {
		return nil, NewDomainError(CodeMemoryNotFound, "记忆不存在: "+req.MemoryID)
	}
	if m.Kind != KindTask || !m.Temporary {
		return nil, NewDomainError(CodeOperationState, "只有临时任务可以提升为长期记忆；"+m.ID+" 类型为 "+string(m.Kind))
	}
	target := req.TargetKind
	if target != KindFact && target != KindPreference {
		return nil, NewDomainError(CodeInvalidInput, "提升目标类型只能是 fact 或 preference")
	}
	text := NormalizeText(req.CanonicalText)
	lines := []string{
		fmt.Sprintf("临时任务 [%s]：%s", m.ID, m.Text),
		fmt.Sprintf("提升为长期 %s（需显式确认，不会自动发生）", target),
	}
	if text != "" {
		lines = append(lines, "提升后规范文本："+text)
	}
	return &OperationPreview{
		Title:       fmt.Sprintf("把临时任务 %s 提升为 %s", m.ID, target),
		Lines:       lines,
		AffectedIDs: []string{m.ID},
	}, nil
}

func (s *Service) previewResolveConflictLocked(req OperationRequest) (*OperationPreview, error) {
	c := s.findConflictLocked(req.ConflictID)
	if c == nil {
		return nil, NewDomainError(CodeConflictNotFound, "冲突不存在: "+req.ConflictID)
	}
	if c.Status != "open" {
		return nil, NewDomainError(CodeConflictNotOpen, "冲突已裁决: "+c.ID)
	}
	switch req.Resolution {
	case ResolutionKeepCurrent, ResolutionAcceptCandidate:
	case ResolutionMerge:
		if NormalizeText(req.MergedText) == "" {
			return nil, NewDomainError(CodeInvalidInput, "merge 裁决必须提供合并后的文本")
		}
	default:
		return nil, NewDomainError(CodeInvalidInput, "未知冲突裁决方式: "+req.Resolution)
	}
	lines := []string{
		fmt.Sprintf("冲突 %s · 主题 %s（%s）", c.ID, c.Topic, c.Kind),
		fmt.Sprintf("  现行 [%s]：%s", c.CanonicalID, c.CanonicalText),
		fmt.Sprintf("  候选 [%s]：%s（来自 %s）", c.CandidateID, c.CandidateText, c.CandidateSess),
		"裁决方式：" + req.Resolution,
	}
	return &OperationPreview{
		Title:       "裁决冲突 " + c.ID,
		Lines:       lines,
		AffectedIDs: []string{c.CanonicalID, c.CandidateID},
	}, nil
}

func (s *Service) recordMemoryChangeLocked(typ, summary string, m *Memory, before *Memory) {
	entry := HistoryEntry{Type: typ, MemoryID: m.ID, Version: m.Version, Summary: summary, After: snapshotMemory(m)}
	if before != nil {
		entry.Before = snapshotMemory(before)
	}
	s.appendHistoryLocked(entry)
}
