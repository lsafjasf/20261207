// Package hints 管理视觉说明（提示）的状态机与人工复核留档，
// 负责把扫描结论转成 stale 检测记录，并把最终结果投递为 JSON 文件。
package hints

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"visualhintwatch/internal/review"
)

// Role 是调用方在一次处理动作中声明的角色，用于最小权限校验。
type Role string

const (
	RoleViewer   Role = "viewer"
	RoleReviewer Role = "reviewer"
	RoleAdmin    Role = "admin"
)

// 各动作所需的最小角色。
var actionRoles = map[string]Role{
	"view":   RoleViewer,
	"ignore": RoleReviewer,
	"update": RoleReviewer,
	"export": RoleViewer,
}

// ErrForbidden 在角色权限不足时返回。
var ErrForbidden = errors.New("forbidden: role lacks permission for this action")

// Store 保存提示状态与决策流水，并发安全。
type Store struct {
	mu        sync.RWMutex
	pageID    string
	baseline  string
	updated   string
	hints     map[string]*review.HintState
	order     []string
	decisions []review.Decision
	createdAt string
	svc       DescriptionService
	now       func() time.Time
}

// DescriptionService 抽象说明更新的外部服务，便于注入故障。
type DescriptionService interface {
	Update(hintID, newDescription string) error
}

// NewStore 创建空存储并绑定 mock 描述服务。
func NewStore(pageID, baseline, updated string, svc DescriptionService) *Store {
	return &Store{
		pageID:    pageID,
		baseline:  baseline,
		updated:   updated,
		hints:     make(map[string]*review.HintState),
		svc:       svc,
		now:       time.Now,
		createdAt: time.Now().Format(time.RFC3339Nano),
	}
}

func (s *Store) stamp() string { return s.now().Format(time.RFC3339Nano) }

// Seed 录入一条提示的初始状态。
func (s *Store) Seed(h review.HintState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if h.CreatedAt == "" {
		h.CreatedAt = s.stamp()
	}
	h.UpdatedAt = h.CreatedAt
	if h.History == nil {
		h.History = []review.HistoryEntry{}
	}
	cp := h
	s.hints[h.ID] = &cp
	s.order = append(s.order, h.ID)
}

// MarkStale 依据区域扫描结论把受影响提示标记为 stale 并追加检测历史。
func (s *Store) MarkStale(regionID, kind string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, h := range s.hints {
		if h.RegionID != regionID || h.Status != review.StatusActive {
			continue
		}
		h.Status = review.StatusStale
		h.UpdatedAt = s.stamp()
		h.History = append(h.History, review.HistoryEntry{
			At:         s.stamp(),
			Action:     "detected_stale",
			Detail:     "区域指纹检测到 " + kind + " 变化，原说明对应视觉主张失效",
			ChangeKind: kind,
		})
	}
}

// IgnoreRequest 是人工忽略动作的入参。
type IgnoreRequest struct {
	HintID string
	Actor  string
	Reason string
}

// UpdateRequest 是人工更新动作的入参。
type UpdateRequest struct {
	HintID         string
	Actor          string
	NewDescription string
}

// Ignore 记录人工忽略理由并校验旧说明，状态转为 ignored。
func (s *Store) Ignore(role Role, req IgnoreRequest) (review.Decision, error) {
	if err := authorize(role, "ignore"); err != nil {
		return review.Decision{}, err
	}
	if req.Reason == "" {
		return review.Decision{}, errors.New("ignore requires a non-empty reason")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.hints[req.HintID]
	if !ok {
		return review.Decision{}, fmt.Errorf("hint %q not found", req.HintID)
	}

	oldDesc := h.Description
	decision := review.Decision{
		ID:                     s.nextDecisionIDLocked(),
		Seq:                    len(s.decisions) + 1,
		Type:                   review.DecisionIgnore,
		HintID:                 h.ID,
		HintTitle:              h.Title,
		RegionID:               h.RegionID,
		Actor:                  req.Actor,
		Reason:                 req.Reason,
		OldDescription:         oldDesc,
		OldDescriptionVerified: verifyOldDescription(oldDesc),
		Outcome:                review.OutcomeIgnored,
		StatusAfter:            review.StatusIgnored,
		CreatedAt:              s.stamp(),
	}

	h.Status = review.StatusIgnored
	h.UpdatedAt = decision.CreatedAt
	h.History = append(h.History, review.HistoryEntry{
		At:     decision.CreatedAt,
		Action: "ignored",
		Actor:  req.Actor,
		Detail: "人工忽略：" + req.Reason,
	})
	s.decisions = append(s.decisions, decision)
	return decision, nil
}

// Update 调用描述服务更新说明；失败时保留旧提示并标记 expired。
func (s *Store) Update(role Role, req UpdateRequest) (review.Decision, error) {
	if err := authorize(role, "update"); err != nil {
		return review.Decision{}, err
	}
	if req.NewDescription == "" {
		return review.Decision{}, errors.New("update requires a non-empty new description")
	}

	s.mu.Lock()
	h, ok := s.hints[req.HintID]
	if !ok {
		s.mu.Unlock()
		return review.Decision{}, fmt.Errorf("hint %q not found", req.HintID)
	}
	oldDesc := h.Description
	decision := review.Decision{
		ID:                     s.nextDecisionIDLocked(),
		Seq:                    len(s.decisions) + 1,
		Type:                   review.DecisionUpdate,
		HintID:                 h.ID,
		HintTitle:              h.Title,
		RegionID:               h.RegionID,
		Actor:                  req.Actor,
		OldDescription:         oldDesc,
		OldDescriptionVerified: verifyOldDescription(oldDesc),
		NewDescription:         req.NewDescription,
		CreatedAt:              s.stamp(),
	}
	s.mu.Unlock()

	if err := s.svc.Update(req.HintID, req.NewDescription); err != nil {
		return s.recordUpdateFailure(h, decision, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	decision.Outcome = review.OutcomeUpdated
	decision.StatusAfter = review.StatusUpdated

	h.Description = req.NewDescription
	h.Status = review.StatusUpdated
	h.VersionBound = s.updated
	h.UpdatedAt = decision.CreatedAt
	h.History = append(h.History, review.HistoryEntry{
		At:     decision.CreatedAt,
		Action: "updated",
		Actor:  req.Actor,
		Detail: "说明已按新版本截图更新",
	})
	s.decisions = append(s.decisions, decision)
	return decision, nil
}

func (s *Store) recordUpdateFailure(h *review.HintState, decision review.Decision, err error) (review.Decision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	decision.Outcome = review.OutcomeUpdateFailedKeptOld
	decision.StatusAfter = review.StatusExpired
	decision.Error = err.Error()

	// 关键规则：更新失败不覆盖旧说明，仅把状态标记为过期。
	h.Status = review.StatusExpired
	h.VersionBound = s.baseline
	h.UpdatedAt = decision.CreatedAt
	h.History = append(h.History, review.HistoryEntry{
		At:     decision.CreatedAt,
		Action: "update_failed",
		Actor:  decision.Actor,
		Detail: "说明更新失败，保留旧提示并标记过期：" + err.Error(),
	})
	s.decisions = append(s.decisions, decision)
	return decision, nil
}

// verifyOldDescription 校验旧说明是否仍可留档：非空即视为可核验。
func verifyOldDescription(desc string) bool {
	return desc != ""
}

func (s *Store) nextDecisionIDLocked() string {
	return fmt.Sprintf("DEC-%04d", len(s.decisions)+1)
}

func authorize(role Role, action string) error {
	required, ok := actionRoles[action]
	if !ok {
		return ErrForbidden
	}
	if roleRank(role) < roleRank(required) {
		return ErrForbidden
	}
	return nil
}

func roleRank(r Role) int {
	switch r {
	case RoleAdmin:
		return 3
	case RoleReviewer:
		return 2
	case RoleViewer:
		return 1
	default:
		return 0
	}
}

// Snapshot 返回当前全部提示状态的深拷贝。
func (s *Store) Snapshot() []review.HintState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]review.HintState, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, cloneHint(*s.hints[id]))
	}
	return out
}

// Decisions 返回决策流水的拷贝。
func (s *Store) Decisions() []review.Decision {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]review.Decision, len(s.decisions))
	copy(out, s.decisions)
	return out
}

func cloneHint(h review.HintState) review.HintState {
	h.History = append([]review.HistoryEntry(nil), h.History...)
	return h
}

// BuildFile 组装符合 visual-hint-review/v1 的投递文件。
func (s *Store) BuildFile() review.ReviewFile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := s.stamp()
	return review.ReviewFile{
		Schema:          "visual-hint-review/v1",
		Task:            "截图更新后视觉说明失真复核",
		PageID:          s.pageID,
		BaselineVersion: s.baseline,
		UpdatedVersion:  s.updated,
		GeneratedAt:     s.createdAt,
		UpdatedAt:       now,
		DecisionCount:   len(s.decisions),
		Decisions:       append([]review.Decision(nil), s.decisions...),
		HintStates:      s.SnapshotLocked(),
	}
}

// SnapshotLocked 在已持锁场景下导出提示状态。
func (s *Store) SnapshotLocked() []review.HintState {
	out := make([]review.HintState, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, cloneHint(*s.hints[id]))
	}
	return out
}

// Export 把复核结果以缩进 JSON 投递到目标文件（自动创建目录）。
func (s *Store) Export(role Role, path string) error {
	if err := authorize(role, "export"); err != nil {
		return err
	}
	payload, err := json.MarshalIndent(s.BuildFile(), "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, payload, 0o644)
}
