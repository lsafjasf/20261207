// Package service implements the process-driven change-note operation
// service: fact-chain recovery, review, ordering, deduplicated delivery,
// targeted withdrawal and rollback-revocation re-review.
package service

import (
	"fmt"
	"strings"
	"time"

	"changenotes/internal/domain"
	"changenotes/internal/factchain"
	"changenotes/internal/store"
)

type Service struct {
	store *store.Store
	now   func() time.Time
}

func New(st *store.Store) *Service {
	return &Service{store: st, now: time.Now}
}

// SetClock overrides the clock (used by deterministic tests).
func (s *Service) SetClock(fn func() time.Time) { s.now = fn }

func (s *Service) Store() *store.Store { return s.store }

// Recover restores the fact chain for a release from its source records.
func (s *Service) Recover(version, actor string) (*factchain.RecoveryResult, error) {
	res, err := factchain.Recover(s.store, version, actor, s.now())
	if err != nil {
		return nil, err
	}
	return clonePtr(res), nil
}

// ListReleases returns all releases (copies).
func (s *Service) ListReleases() []domain.Release {
	s.store.RLock()
	defer s.store.RUnlock()
	out := make([]domain.Release, 0, len(s.store.State().Releases))
	for _, r := range s.store.State().Releases {
		out = append(out, cloneJSON(*r))
	}
	return out
}

// GetRelease returns the release with its paragraphs in current order.
func (s *Service) GetRelease(version string) (*ReleaseView, error) {
	s.store.RLock()
	defer s.store.RUnlock()
	return buildReleaseViewLocked(s.store.State(), version)
}

func (s *Service) ListCommits() []domain.Commit {
	s.store.RLock()
	defer s.store.RUnlock()
	out := make([]domain.Commit, 0, len(s.store.State().Commits))
	for _, c := range s.store.State().Commits {
		out = append(out, cloneJSON(*c))
	}
	return out
}

func (s *Service) ListIncidents() []domain.Incident {
	s.store.RLock()
	defer s.store.RUnlock()
	out := make([]domain.Incident, 0, len(s.store.State().Incidents))
	for _, in := range s.store.State().Incidents {
		out = append(out, cloneJSON(*in))
	}
	return out
}

func (s *Service) GetIncident(id string) (*domain.Incident, error) {
	s.store.RLock()
	defer s.store.RUnlock()
	in := findIncident(s.store.State(), id)
	if in == nil {
		return nil, domain.NotFound("故障记录不存在: " + id)
	}
	return clonePtr(in), nil
}

func (s *Service) ListRollbacks() []domain.Rollback {
	s.store.RLock()
	defer s.store.RUnlock()
	out := make([]domain.Rollback, 0, len(s.store.State().Rollbacks))
	for _, rb := range s.store.State().Rollbacks {
		out = append(out, cloneJSON(*rb))
	}
	return out
}

func (s *Service) ListWithdrawals() []domain.Withdrawal {
	s.store.RLock()
	defer s.store.RUnlock()
	out := make([]domain.Withdrawal, 0, len(s.store.State().Withdrawals))
	for _, w := range s.store.State().Withdrawals {
		out = append(out, cloneJSON(*w))
	}
	return out
}

func (s *Service) ListAudit() []domain.AuditEvent {
	s.store.RLock()
	defer s.store.RUnlock()
	out := make([]domain.AuditEvent, 0, len(s.store.State().Events))
	for _, e := range s.store.State().Events {
		out = append(out, cloneJSON(*e))
	}
	return out
}

func (s *Service) ConflictSummary(version string) (*domain.ConflictSummary, error) {
	return factchain.BuildConflictSummary(s.store, version)
}

// StartReview advances the release workflow into the reviewing stage.
func (s *Service) StartReview(version, actor string) (*ReleaseView, error) {
	s.store.Lock()
	defer s.store.Unlock()
	state := s.store.State()
	rel := findRelease(state, version)
	if rel == nil {
		return nil, domain.NotFound("发布版本不存在: " + version)
	}
	if rel.Stage == domain.StageDraft {
		return nil, domain.Conflict("请先从提交/故障/回滚记录恢复事实链")
	}
	if rel.Stage == domain.StageReviewing {
		return buildReleaseViewLocked(state, version)
	}
	rel.Stage = domain.StageReviewing
	at := stamp(s.now())
	rel.UpdatedAt = at
	addAuditLocked(state, s.store, "review_started", version, version, "流程进入复核阶段", actor, at)
	if err := s.store.PersistLocked(store.TableReleases); err != nil {
		return nil, err
	}
	if err := s.store.PersistLocked(store.TableEvents); err != nil {
		return nil, err
	}
	return buildReleaseViewLocked(state, version)
}

// ReviewParagraph records a human review decision on one paragraph.
func (s *Service) ReviewParagraph(version, paragraphID, decision, actor, comment string) (*domain.Paragraph, error) {
	target, newState, err := reviewDecision(decision)
	if err != nil {
		return nil, err
	}
	s.store.Lock()
	defer s.store.Unlock()
	state := s.store.State()
	p := findParagraph(state, version, paragraphID)
	if p == nil {
		return nil, domain.NotFound("段落不存在: " + paragraphID)
	}
	if p.State == domain.StateWithdrawn {
		return nil, domain.Conflict("段落已撤回，不能继续复核: " + paragraphID)
	}
	at := stamp(s.now())
	old := p.State
	p.State = newState
	p.UpdatedAt = at
	p.History = append(p.History, domain.ParagraphEvent{
		At: at, Action: "review_" + target, Actor: actor, From: old, To: newState, Reason: comment,
	})
	addAuditLocked(state, s.store, "paragraph_reviewed", version, p.ID,
		fmt.Sprintf("decision=%s %s->%s", decision, old, newState), actor, at)
	if err := s.store.PersistLocked(store.TableParagraphs); err != nil {
		return nil, err
	}
	if err := s.store.PersistLocked(store.TableEvents); err != nil {
		return nil, err
	}
	return clonePtr(p), nil
}

func reviewDecision(decision string) (action, state string, err error) {
	switch strings.ToLower(strings.TrimSpace(decision)) {
	case "approve", "approved":
		return "approve", domain.StateApproved, nil
	case "request_changes", "changes":
		return "request_changes", domain.StateChangesRequested, nil
	case "reject", "rejected":
		return "reject", domain.StateRejected, nil
	default:
		return "", "", domain.Invalid("decision 必须是 approve / request_changes / reject")
	}
}

// Reorder applies a new paragraph order. The supplied ids define the leading
// sequence; paragraphs omitted from the request keep their relative order and
// are appended. The operation is allowed while the process is moving.
func (s *Service) Reorder(version string, ids []string, actor string) (*ReleaseView, error) {
	if len(ids) == 0 {
		return nil, domain.Invalid("order 不能为空")
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if id == "" {
			return nil, domain.Invalid("order 包含空段落 id")
		}
		if seen[id] {
			return nil, domain.Invalid("order 包含重复段落 id: " + id)
		}
		seen[id] = true
	}
	s.store.Lock()
	defer s.store.Unlock()
	state := s.store.State()
	rel := findRelease(state, version)
	if rel == nil {
		return nil, domain.NotFound("发布版本不存在: " + version)
	}
	byID := map[string]*domain.Paragraph{}
	for _, p := range paragraphsOf(state, version) {
		byID[p.ID] = p
	}
	for _, id := range ids {
		if byID[id] == nil {
			return nil, domain.NotFound("段落不属于该发布版本: " + id)
		}
	}

	sequence := make([]*domain.Paragraph, 0, len(byID))
	for _, id := range ids {
		sequence = append(sequence, byID[id])
	}
	rest := make([]*domain.Paragraph, 0)
	for _, p := range paragraphsOf(state, version) {
		if !seen[p.ID] {
			rest = append(rest, p)
		}
	}
	sequence = append(sequence, rest...)

	at := stamp(s.now())
	for i, p := range sequence {
		newOrder := i + 1
		if p.Order != newOrder {
			oldOrder := p.Order
			p.Order = newOrder
			p.UpdatedAt = at
			p.History = append(p.History, domain.ParagraphEvent{
				At: at, Action: "reordered", Actor: actor,
				Reason: fmt.Sprintf("position %d -> %d", oldOrder, newOrder),
			})
		}
	}
	if rel.Stage == domain.StageRecovered || rel.Stage == domain.StageReviewing {
		rel.Stage = domain.StageOrdered
	}
	rel.UpdatedAt = at
	addAuditLocked(state, s.store, "paragraphs_reordered", version, version,
		"new_order="+strings.Join(orderedIDs(sequence), ","), actor, at)
	if err := s.store.PersistLocked(store.TableParagraphs); err != nil {
		return nil, err
	}
	if err := s.store.PersistLocked(store.TableReleases); err != nil {
		return nil, err
	}
	if err := s.store.PersistLocked(store.TableEvents); err != nil {
		return nil, err
	}
	return buildReleaseViewLocked(state, version)
}

func orderedIDs(ps []*domain.Paragraph) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.ID
	}
	return out
}
