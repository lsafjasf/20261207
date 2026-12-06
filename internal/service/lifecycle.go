package service

import (
	"fmt"
	"strings"

	"changenotes/internal/domain"
	"changenotes/internal/store"
)

// WithdrawRequest is a withdrawal event. The blast radius is limited to the
// targeted paragraph (or the paragraphs bound to one source); all other
// paragraphs are left untouched.
type WithdrawRequest struct {
	ReleaseVersion string `json:"release_version"`
	TargetType     string `json:"target_type"`
	TargetID       string `json:"target_id"`
	Reason         string `json:"reason"`
	Actor          string `json:"actor"`
}

// WithdrawResult returns the withdrawal record and exactly the affected
// paragraphs (copies).
type WithdrawResult struct {
	Withdrawal *domain.Withdrawal  `json:"withdrawal"`
	Affected   []*domain.Paragraph `json:"affected_paragraphs"`
}

// Withdraw applies a withdrawal event to the matching paragraph(s) only.
func (s *Service) Withdraw(req WithdrawRequest) (*WithdrawResult, error) {
	req.ReleaseVersion = strings.TrimSpace(req.ReleaseVersion)
	req.TargetType = strings.ToLower(strings.TrimSpace(req.TargetType))
	req.TargetID = strings.TrimSpace(req.TargetID)
	req.Reason = strings.TrimSpace(req.Reason)
	req.Actor = strings.TrimSpace(req.Actor)
	if req.ReleaseVersion == "" || req.TargetID == "" {
		return nil, domain.Invalid("release_version 与 target_id 必填")
	}
	if req.TargetType == "" {
		req.TargetType = "paragraph"
	}
	if req.TargetType != "paragraph" && req.TargetType != "source" {
		return nil, domain.Invalid("target_type 必须是 paragraph 或 source")
	}
	if req.Actor == "" {
		req.Actor = "operator"
	}
	if req.Reason == "" {
		req.Reason = "未填写撤回理由"
	}

	s.store.Lock()
	defer s.store.Unlock()
	state := s.store.State()
	if findRelease(state, req.ReleaseVersion) == nil {
		return nil, domain.NotFound("发布版本不存在: " + req.ReleaseVersion)
	}

	targets := make([]*domain.Paragraph, 0)
	switch req.TargetType {
	case "paragraph":
		p := findParagraph(state, req.ReleaseVersion, req.TargetID)
		if p == nil {
			return nil, domain.NotFound("目标段落不存在: " + req.TargetID)
		}
		targets = append(targets, p)
	case "source":
		kind, id := splitSourceTarget(req.TargetID)
		if kind == "" || id == "" {
			return nil, domain.Invalid("source 目标格式应为 kind:id，例如 incident:INC-2041")
		}
		for _, p := range paragraphsOf(state, req.ReleaseVersion) {
			if hasRef(p, kind, id) || p.FactKey == kind+":"+id {
				targets = append(targets, p)
			}
		}
		if len(targets) == 0 {
			return nil, domain.NotFound("没有段落关联来源 " + req.TargetID)
		}
	}

	at := stamp(s.now())
	w := &domain.Withdrawal{
		ID:             s.store.NextIDLocked("WD"),
		ReleaseVersion: req.ReleaseVersion,
		TargetType:     req.TargetType,
		TargetID:       req.TargetID,
		Reason:         req.Reason,
		Actor:          req.Actor,
		At:             at,
	}
	affectedIDs := make([]string, 0, len(targets))
	for _, p := range targets {
		if p.State == domain.StateWithdrawn {
			return nil, domain.Conflict("段落已处于撤回状态: " + p.ID)
		}
		old := p.State
		p.State = domain.StateWithdrawn
		p.WithdrawalID = w.ID
		p.UpdatedAt = at
		p.History = append(p.History, domain.ParagraphEvent{
			At: at, Action: "withdraw", Actor: req.Actor, From: old, To: domain.StateWithdrawn,
			Reason: req.Reason, EventID: w.ID,
		})
		affectedIDs = append(affectedIDs, p.ID)
	}
	w.AffectedParagraphIDs = affectedIDs
	state.Withdrawals = append(state.Withdrawals, w)
	addAuditLocked(state, s.store, "withdrawal_applied", req.ReleaseVersion, req.TargetID,
		fmt.Sprintf("event=%s affected=%s reason=%s", w.ID, strings.Join(affectedIDs, ","), req.Reason),
		req.Actor, at)

	for _, table := range []string{store.TableParagraphs, store.TableWithdrawals, store.TableEvents} {
		if err := s.store.PersistLocked(table); err != nil {
			return nil, err
		}
	}
	affectedCopies := make([]*domain.Paragraph, 0, len(targets))
	for _, p := range targets {
		affectedCopies = append(affectedCopies, clonePtr(p))
	}
	return &WithdrawResult{Withdrawal: clonePtr(w), Affected: affectedCopies}, nil
}

func splitSourceTarget(target string) (kind, id string) {
	idx := strings.Index(target, ":")
	if idx < 0 {
		return "", ""
	}
	return strings.TrimSpace(target[:idx]), strings.TrimSpace(target[idx+1:])
}

// RollbackDetail is the revocation response: the rollback record, the
// retained failure (incident) record and the paragraphs sent back to review.
type RollbackDetail struct {
	Rollback           *domain.Rollback    `json:"rollback"`
	FailureRecord      *domain.Incident    `json:"failure_record,omitempty"`
	AffectedParagraphs []*domain.Paragraph `json:"affected_paragraphs"`
	RetainedSources    []domain.SourceRef  `json:"retained_sources"`
}

// RevokeRollback撤销一条回滚事件：相关说明回到重新审查状态；故障记录、
// 处理状态时间线与来源引用全部保留。
func (s *Service) RevokeRollback(rollbackID, reason, actor string) (*RollbackDetail, error) {
	rollbackID = strings.TrimSpace(rollbackID)
	reason = strings.TrimSpace(reason)
	actor = strings.TrimSpace(actor)
	if rollbackID == "" {
		return nil, domain.Invalid("rollback id 必填")
	}
	if reason == "" {
		reason = "回滚事件撤销，相关说明重新审查"
	}
	if actor == "" {
		actor = "security"
	}

	s.store.Lock()
	defer s.store.Unlock()
	state := s.store.State()
	rb := findRollback(state, rollbackID)
	if rb == nil {
		return nil, domain.NotFound("回滚记录不存在: " + rollbackID)
	}
	if rb.Status == domain.RollbackRevoked {
		return nil, domain.Conflict("回滚事件已撤销: " + rollbackID)
	}
	at := stamp(s.now())
	oldStatus := rb.Status
	rb.Status = domain.RollbackRevoked
	rb.RevokedAt = at
	rb.RevokeReason = reason
	rb.Timeline = append(rb.Timeline, domain.TimelineEvent{
		At: at, Action: "revoked", Actor: actor, Detail: reason,
	})

	related := make([]*domain.Paragraph, 0)
	for _, p := range paragraphsOf(state, rb.ReleaseVersion) {
		relatedToRollback := hasRef(p, domain.SourceRollback, rb.ID) ||
			p.FactKey == "rollback:"+rb.ID
		triggerIncidentParagraph := rb.IncidentID != "" && p.FactKey == "incident:"+rb.IncidentID
		if !relatedToRollback && !triggerIncidentParagraph {
			continue
		}
		oldState := p.State
		p.State = domain.StateRereview
		p.UpdatedAt = at
		if p.FactKey == "rollback:"+rb.ID {
			p.SourceStatus = domain.RollbackRevoked
		}
		p.History = append(p.History, domain.ParagraphEvent{
			At: at, Action: "rollback_revoked_rereview", Actor: actor,
			From: oldState, To: domain.StateRereview,
			Reason:  fmt.Sprintf("回滚 %s 撤销（%s），相关说明重新审查；失败记录与来源保留", rb.ID, reason),
			EventID: rb.ID,
		})
		related = append(related, p)
	}

	failure := findIncident(state, rb.IncidentID)
	retained := []domain.SourceRef{
		{Kind: domain.SourceRollback, ID: rb.ID},
		{Kind: domain.SourceIncident, ID: rb.IncidentID},
		{Kind: domain.SourceCommit, ID: rb.RolledBackCommitID},
	}
	addAuditLocked(state, s.store, "rollback_revoked", rb.ReleaseVersion, rb.ID,
		fmt.Sprintf("status=%s->%s affected_paragraphs=%d failure=%s retained=true reason=%s",
			oldStatus, domain.RollbackRevoked, len(related), rb.IncidentID, reason),
		actor, at)

	for _, table := range []string{store.TableRollbacks, store.TableParagraphs, store.TableEvents} {
		if err := s.store.PersistLocked(table); err != nil {
			return nil, err
		}
	}
	detail := &RollbackDetail{
		Rollback:           clonePtr(rb),
		AffectedParagraphs: make([]*domain.Paragraph, 0, len(related)),
		RetainedSources:    retained,
	}
	if failure != nil {
		detail.FailureRecord = clonePtr(failure)
	}
	for _, p := range related {
		detail.AffectedParagraphs = append(detail.AffectedParagraphs, clonePtr(p))
	}
	return detail, nil
}

// GetRollback returns a rollback with its retained failure record and related
// paragraphs, used for audit after revocation.
func (s *Service) GetRollback(id string) (*RollbackDetail, error) {
	s.store.RLock()
	defer s.store.RUnlock()
	state := s.store.State()
	rb := findRollback(state, id)
	if rb == nil {
		return nil, domain.NotFound("回滚记录不存在: " + id)
	}
	detail := &RollbackDetail{
		Rollback:        clonePtr(rb),
		RetainedSources: []domain.SourceRef{{Kind: domain.SourceRollback, ID: rb.ID}},
	}
	if f := findIncident(state, rb.IncidentID); f != nil {
		detail.FailureRecord = clonePtr(f)
		detail.RetainedSources = append(detail.RetainedSources, domain.SourceRef{Kind: domain.SourceIncident, ID: f.ID})
	}
	detail.RetainedSources = append(detail.RetainedSources, domain.SourceRef{Kind: domain.SourceCommit, ID: rb.RolledBackCommitID})
	for _, p := range paragraphsOf(state, rb.ReleaseVersion) {
		if hasRef(p, domain.SourceRollback, rb.ID) || p.FactKey == "rollback:"+rb.ID ||
			(rb.IncidentID != "" && p.FactKey == "incident:"+rb.IncidentID) {
			detail.AffectedParagraphs = append(detail.AffectedParagraphs, clonePtr(p))
		}
	}
	return detail, nil
}
