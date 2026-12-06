package ownership

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// DefaultReviewThreshold 是允许的候选人分数最大漂移阈值。
const DefaultReviewThreshold = 0.25

// Service 组合 mock 数据、打分器与版本化 JSON 存储。
type Service struct {
	mock      *MockStore
	store     *Store
	clock     Clock
	threshold float64
}

func NewService(mockDir, dataDir string, clock Clock) *Service {
	if clock == nil {
		clock = SystemClock{}
	}
	return &Service{
		mock:      NewMockStore(mockDir),
		store:     NewStore(dataDir),
		clock:     clock,
		threshold: DefaultReviewThreshold,
	}
}

func (s *Service) now() time.Time { return s.clock.Now().UTC() }

func (s *Service) scorer() (*Scorer, error) {
	roles, err := s.mock.Roles()
	if err != nil {
		return nil, err
	}
	verifs, err := s.mock.Verifications()
	if err != nil {
		return nil, err
	}
	return NewScorer(roles, verifs, s.clock), nil
}

func (s *Service) contributions() ([]Contribution, error) {
	return s.mock.Contributions()
}

// Candidates 重算某目录候选人（忽略人工覆盖）。
func (s *Service) Candidates(path string) ([]Candidate, error) {
	scorer, err := s.scorer()
	if err != nil {
		return nil, err
	}
	contribs, err := s.contributions()
	if err != nil {
		return nil, err
	}
	return scorer.Score(contribs, path), nil
}

// EffectiveOwner 返回当前生效负责人：优先未过期人工覆盖，否则取计算榜首。
func (s *Service) EffectiveOwner(path string) (map[string]any, error) {
	path = normalizePath(path)
	now := s.now()
	ov, active, err := s.store.ActiveOverride(path, now.Format(timeLayout))
	if err != nil {
		return nil, err
	}
	candidates, err := s.Candidates(path)
	if err != nil {
		return nil, err
	}
	resp := map[string]any{
		"path":       path,
		"candidates": candidates,
		"computedAt": now,
	}
	if active {
		resp["source"] = "override"
		resp["owner"] = ov.User
		resp["override"] = ov
		return resp, nil
	}
	resp["source"] = "computed"
	if len(candidates) > 0 {
		resp["owner"] = candidates[0].User
		if !ov.ExpiresAt.IsZero() && !ov.ExpiresAt.After(now) && ov.Status != "rejected" {
			resp["needsReview"] = true
		}
	} else {
		resp["owner"] = nil
	}
	return resp, nil
}

// AddOverride 新建一个带有效期的人工覆盖，按版本写入 JSON。
func (s *Service) AddOverride(path, user, reviewer, reason string, ttl time.Duration) (Override, error) {
	path = normalizePath(path)
	if path == "" || user == "" {
		return Override{}, errors.New("path and user are required")
	}
	now := s.now()
	scorer, err := s.scorer()
	if err != nil {
		return Override{}, err
	}
	_, roleVer, _ := scorer.roleScore(user, now)
	o := Override{
		Path:      path,
		User:      user,
		RoleVer:   roleVer,
		ExpiresAt: now.Add(ttl),
		CreatedAt: now,
		Reviewer:  reviewer,
		Reason:    reason,
	}
	return s.store.SaveOverride(o, now.Format(timeLayout))
}

func rankMap(cs []Candidate) map[string]int {
	m := make(map[string]int, len(cs))
	for i, c := range cs {
		m[c.User] = i + 1
	}
	return m
}

// RecomputeExpired 处理覆盖到期：标记过期、重新计算候选人、对比历史快照与差异范围。
func (s *Service) RecomputeExpired(path string) (Snapshot, error) {
	path = normalizePath(path)
	now := s.now()
	ov, active, err := s.store.ActiveOverride(path, now.Format(timeLayout))
	if err != nil {
		return Snapshot{}, err
	}
	if active {
		return Snapshot{}, fmt.Errorf("override for %q is still active until %s", path, ov.ExpiresAt.Format(timeLayout))
	}

	before, err := s.Candidates(path)
	if err != nil {
		return Snapshot{}, err
	}
	expired, err := s.store.ExpireOverride(path, now.Format(timeLayout))
	if err != nil {
		return Snapshot{}, err
	}
	after, err := s.Candidates(path)
	if err != nil {
		return Snapshot{}, err
	}

	diffs, maxDelta := buildDiffs(before, after)
	ownerChanged := false
	if len(before) > 0 && len(after) > 0 {
		ownerChanged = before[0].User != after[0].User
	}
	needsReview := ownerChanged || maxDelta > s.threshold

	safePath := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-':
			return r
		default:
			return '-'
		}
	}, path)
	snap := Snapshot{
		ID:           fmt.Sprintf("snap-%d-%s", now.Unix(), safePath),
		Path:         path,
		ExpiredUser:  expired.User,
		Version:      expired.Version,
		CreatedAt:    now,
		Before:       before,
		After:        after,
		Diffs:        diffs,
		MaxDelta:     round3(maxDelta),
		OwnerChanged: ownerChanged,
		NeedsReview:  needsReview,
		Threshold:    s.threshold,
	}
	if err := s.store.SaveSnapshot(snap); err != nil {
		return Snapshot{}, err
	}
	return snap, nil
}

func buildDiffs(before, after []Candidate) ([]DiffEntry, float64) {
	bRank, aRank := rankMap(before), rankMap(after)
	users := map[string]struct{}{}
	for _, c := range before {
		users[c.User] = struct{}{}
	}
	for _, c := range after {
		users[c.User] = struct{}{}
	}
	bScore := map[string]float64{}
	for _, c := range before {
		bScore[c.User] = c.Score
	}
	aScore := map[string]float64{}
	for _, c := range after {
		aScore[c.User] = c.Score
	}
	diffs := make([]DiffEntry, 0, len(users))
	maxDelta := 0.0
	for u := range users {
		delta := aScore[u] - bScore[u]
		d := DiffEntry{
			User:        u,
			BeforeScore: bScore[u],
			AfterScore:  aScore[u],
			Delta:       round3(delta),
			BeforeRank:  bRank[u],
			AfterRank:   aRank[u],
			RankDelta:   bRank[u] - aRank[u],
		}
		if math.Abs(delta) > maxDelta {
			maxDelta = math.Abs(delta)
		}
		diffs = append(diffs, d)
	}
	sort.Slice(diffs, func(i, j int) bool { return diffs[i].User < diffs[j].User })
	return diffs, maxDelta
}

// Review 记录人工复核结论。
func (s *Service) Review(path, status, note, expiresAt string) (Override, error) {
	path = normalizePath(path)
	if _, active, err := s.store.ActiveOverride(path, s.now().Format(timeLayout)); err != nil {
		return Override{}, err
	} else if active {
		return Override{}, errors.New("override is still active; review only applies to expired overrides")
	}
	return s.store.ReviewOverride(normalizePath(path), status, note, expiresAt, s.now().Format(timeLayout))
}

func (s *Service) ListOverrides() ([]Override, int, error) {
	return s.store.ListOverrides()
}

func (s *Service) Snapshots() ([]Snapshot, error) { return s.store.Snapshots() }

func (s *Service) Snapshot(id string) (Snapshot, error) { return s.store.Snapshot(id) }
