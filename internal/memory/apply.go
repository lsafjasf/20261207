package memory

import (
	"fmt"
)

// applyOperationLocked executes a validated, token-confirmed plan. It is the
// only place where split/merge/promote/conflict effects mutate records.
func (s *Service) applyOperationLocked(plan *OperationPlan) (*OperationResult, error) {
	switch plan.Type {
	case OpMerge:
		return s.applyMergeLocked(plan)
	case OpSplit:
		return s.applySplitLocked(plan)
	case OpPromote:
		return s.applyPromoteLocked(plan)
	case OpResolveConflict:
		return s.applyResolveConflictLocked(plan)
	default:
		return nil, NewDomainError(CodeInvalidInput, "未知操作类型: "+string(plan.Type))
	}
}

func (s *Service) applyMergeLocked(plan *OperationPlan) (*OperationResult, error) {
	req := plan.Request
	canonical := s.findMemoryLocked(req.MemoryIDs[0])
	if canonical == nil {
		return nil, NewDomainError(CodeMemoryNotFound, "记忆不存在: "+req.MemoryIDs[0])
	}
	canonicalBefore := *canonical

	canonicalText := NormalizeText(req.CanonicalText)
	if canonicalText != "" && canonicalText != canonical.Text {
		canonical.Text = canonicalText
		canonical.Fingerprint = Fingerprint(canonical.Kind, canonicalText)
		canonical.Version++
	}

	affected := append([]string{}, req.MemoryIDs...)
	for _, id := range req.MemoryIDs[1:] {
		other := s.findMemoryLocked(id)
		if other == nil {
			return nil, NewDomainError(CodeMemoryNotFound, "记忆不存在: "+id)
		}
		otherBefore := *other
		canonical.Sources = mergeSourceRefs(canonical.Sources, other.Sources)
		canonical.Occurrences += other.Occurrences
		if other.FirstSeenAt.Before(canonical.FirstSeenAt) {
			canonical.FirstSeenAt = other.FirstSeenAt
		}
		if other.LastSeenAt.After(canonical.LastSeenAt) {
			canonical.LastSeenAt = other.LastSeenAt
		}
		canonical.Tags = mergeTags(canonical.Tags, other.Tags)
		other.Status = StatusMerged
		other.MergedInto = canonical.ID
		other.UpdatedAt = s.clock()
		s.recordMemoryChangeLocked("memory_merged",
			fmt.Sprintf("记忆 %s 合并进 %s", other.ID, canonical.ID), other, &otherBefore)
	}
	canonical.UpdatedAt = s.clock()
	s.recordMemoryChangeLocked("memory_merged",
		fmt.Sprintf("合并完成，规范记忆 %s 现累计 %d 次出现", canonical.ID, canonical.Occurrences),
		canonical, &canonicalBefore)

	return &OperationResult{
		AppliedAt:   s.clock(),
		CanonicalID: canonical.ID,
		AffectedIDs: affected,
		Detail:      fmt.Sprintf("%d 条同类型记忆合并为 %s", len(req.MemoryIDs), canonical.ID),
	}, nil
}

func (s *Service) applySplitLocked(plan *OperationPlan) (*OperationResult, error) {
	req := plan.Request
	source := s.findMemoryLocked(req.MemoryID)
	if source == nil {
		return nil, NewDomainError(CodeMemoryNotFound, "记忆不存在: "+req.MemoryID)
	}
	sourceBefore := *source
	now := s.clock()
	newIDs := []string{}
	for _, part := range req.Parts {
		kind := part.Kind
		if kind == "" {
			kind = source.Kind
		}
		text := NormalizeText(part.Text)
		mem := &Memory{
			ID:          nextID("mem", s.allMemoryIDsLocked()),
			Kind:        kind,
			Text:        text,
			Fingerprint: Fingerprint(kind, text),
			Topic:       firstNonEmpty(part.Topic, source.Topic),
			Value:       firstNonEmpty(part.Value, source.Value),
			Status:      StatusActive,
			Temporary:   kind == KindTask,
			Sources:     append([]SourceRef(nil), source.Sources...),
			Occurrences: source.Occurrences,
			Version:     1,
			Tags:        append([]string(nil), source.Tags...),
			FirstSeenAt: source.FirstSeenAt,
			LastSeenAt:  source.LastSeenAt,
			UpdatedAt:   now,
		}
		if kind == KindTask && source.ExpiresAt != nil {
			exp := *source.ExpiresAt
			mem.ExpiresAt = &exp
		}
		s.memories = append(s.memories, *mem)
		newIDs = append(newIDs, mem.ID)
		s.recordMemoryChangeLocked("memory_created",
			fmt.Sprintf("拆分产生新记忆 %s：%s", mem.ID, mem.Text), mem, nil)
	}

	source = s.findMemoryLocked(req.MemoryID)
	source.Status = StatusSplit
	source.SplitInto = newIDs
	source.Version++
	source.UpdatedAt = now
	s.recordMemoryChangeLocked("memory_split",
		fmt.Sprintf("原记忆 %s 已拆分为 %v", source.ID, newIDs), source, &sourceBefore)

	return &OperationResult{
		AppliedAt:   now,
		CanonicalID: source.ID,
		AffectedIDs: []string{source.ID},
		NewIDs:      newIDs,
		Detail:      fmt.Sprintf("记忆 %s 拆分为 %d 条：%v", source.ID, len(newIDs), newIDs),
	}, nil
}

func (s *Service) applyPromoteLocked(plan *OperationPlan) (*OperationResult, error) {
	req := plan.Request
	m := s.findMemoryLocked(req.MemoryID)
	if m == nil {
		return nil, NewDomainError(CodeMemoryNotFound, "记忆不存在: "+req.MemoryID)
	}
	before := *m
	target := req.TargetKind
	text := NormalizeText(req.CanonicalText)
	if text != "" && text != m.Text {
		m.Text = text
		m.Fingerprint = Fingerprint(target, text)
	} else {
		m.Fingerprint = Fingerprint(target, m.Text)
	}
	m.Kind = target
	m.Temporary = false
	m.ExpiresAt = nil
	m.PromotedBy = plan.ID
	promotedAt := s.clock()
	m.PromotedAt = &promotedAt
	m.Version++
	m.UpdatedAt = promotedAt
	s.recordMemoryChangeLocked("memory_promoted",
		fmt.Sprintf("临时任务 %s 经确认提升为长期 %s", m.ID, target), m, &before)

	return &OperationResult{
		AppliedAt:   promotedAt,
		CanonicalID: m.ID,
		AffectedIDs: []string{m.ID},
		Detail:      fmt.Sprintf("临时任务 %s 已提升为 %s（操作 %s）", m.ID, target, plan.ID),
	}, nil
}

func (s *Service) applyResolveConflictLocked(plan *OperationPlan) (*OperationResult, error) {
	req := plan.Request
	c := s.findConflictLocked(req.ConflictID)
	if c == nil {
		return nil, NewDomainError(CodeConflictNotFound, "冲突不存在: "+req.ConflictID)
	}
	canonical := s.findMemoryLocked(c.CanonicalID)
	candidate := s.findMemoryLocked(c.CandidateID)
	if canonical == nil || candidate == nil {
		return nil, NewDomainError(CodeConflictNotFound, "冲突关联的记忆记录缺失: "+c.ID)
	}
	canonicalBefore := *canonical
	candidateBefore := *candidate
	now := s.clock()

	c.Status = "resolved"
	c.Resolution = req.Resolution
	c.ResolvedBy = req.Actor
	c.OperationID = plan.ID
	c.ResolvedAt = &now

	switch req.Resolution {
	case ResolutionKeepCurrent:
		candidate.Status = StatusSuperseded
		candidate.SupersededBy = canonical.ID
		candidate.UpdatedAt = now
		s.recordMemoryChangeLocked("conflict_resolved",
			fmt.Sprintf("冲突 %s 裁决保留现行 %s，候选 %s 作废", c.ID, canonical.ID, candidate.ID),
			candidate, &candidateBefore)
		s.recordMemoryChangeLocked("conflict_resolved",
			fmt.Sprintf("冲突 %s 裁决保留现行摘要 %s", c.ID, canonical.ID), canonical, &canonicalBefore)
		c.CanonicalAfter = canonical.Text

	case ResolutionAcceptCandidate:
		candidate.Status = StatusActive
		candidate.Version++
		candidate.UpdatedAt = now
		canonical.Status = StatusSuperseded
		canonical.SupersededBy = candidate.ID
		canonical.UpdatedAt = now
		s.recordMemoryChangeLocked("conflict_resolved",
			fmt.Sprintf("冲突 %s 接受候选 %s 成为现行记忆", c.ID, candidate.ID), candidate, &candidateBefore)
		s.recordMemoryChangeLocked("conflict_resolved",
			fmt.Sprintf("冲突 %s 原现行 %s 被取代", c.ID, canonical.ID), canonical, &canonicalBefore)
		c.CanonicalID = candidate.ID
		c.CanonicalText = candidate.Text
		c.CanonicalValue = candidate.Value
		c.CanonicalAfter = candidate.Text

	case ResolutionMerge:
		mergedText := NormalizeText(req.MergedText)
		canonical.Text = mergedText
		canonical.Fingerprint = Fingerprint(canonical.Kind, mergedText)
		canonical.Version++
		canonical.Sources = mergeSourceRefs(canonical.Sources, candidate.Sources)
		canonical.Occurrences += candidate.Occurrences
		canonical.UpdatedAt = now
		candidate.Status = StatusMerged
		candidate.MergedInto = canonical.ID
		candidate.UpdatedAt = now
		s.recordMemoryChangeLocked("conflict_resolved",
			fmt.Sprintf("冲突 %s 合并为 %s 的新文本", c.ID, canonical.ID), canonical, &canonicalBefore)
		s.recordMemoryChangeLocked("memory_merged",
			fmt.Sprintf("冲突候选 %s 合并进 %s", candidate.ID, canonical.ID), candidate, &candidateBefore)
		c.CanonicalAfter = mergedText
	}

	s.appendHistoryLocked(HistoryEntry{
		Type:        "conflict_resolved",
		OperationID: plan.ID,
		Summary:     fmt.Sprintf("冲突 %s 裁决为 %s", c.ID, req.Resolution),
	})

	return &OperationResult{
		AppliedAt:   now,
		CanonicalID: c.CanonicalID,
		ConflictID:  c.ID,
		AffectedIDs: []string{canonical.ID, candidate.ID},
		Detail:      fmt.Sprintf("冲突 %s 已按 %s 裁决", c.ID, req.Resolution),
	}, nil
}

func mergeSourceRefs(a, b []SourceRef) []SourceRef {
	seen := map[string]bool{}
	out := make([]SourceRef, 0, len(a)+len(b))
	for _, ref := range append(append([]SourceRef{}, a...), b...) {
		key := ref.SessionID + "|" + ref.ItemID
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, ref)
	}
	return out
}

func mergeTags(a, b []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(a)+len(b))
	for _, tag := range append(append([]string{}, a...), b...) {
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, tag)
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
