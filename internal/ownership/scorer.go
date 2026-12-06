package ownership

import (
	"math"
	"sort"
	"strings"
	"time"
)

// Clock 抽象当前时间，便于测试中注入固定时间。
type Clock interface {
	Now() time.Time
}

type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now().UTC() }

// 提交活跃度按 180 天半衰期衰减。
const commitHalfLifeDays = 180.0

// DemotionFactor 是组织调整后旧负责人的降权系数。
const DemotionFactor = 0.5

var defaultRoleWeights = map[string]float64{
	"tech_lead":    1.0,
	"maintainer":   0.8,
	"contributor":  0.5,
	"former_owner": 0.3,
}

// Scorer 依据提交历史、目录与角色版本计算候选人。
type Scorer struct {
	roles        []RoleAssignment
	verification []Verification
	weights      map[string]float64
	clock        Clock
}

func NewScorer(roles []RoleAssignment, verifications []Verification, clock Clock) *Scorer {
	if clock == nil {
		clock = SystemClock{}
	}
	copied := make(map[string]float64, len(defaultRoleWeights))
	for k, v := range defaultRoleWeights {
		copied[k] = v
	}
	return &Scorer{roles: roles, verification: verifications, weights: copied, clock: clock}
}

func normalizePath(p string) string {
	p = strings.TrimSpace(p)
	p = strings.TrimPrefix(p, "/")
	p = strings.TrimSuffix(p, "/")
	return p
}

func pathMatches(prefix, target string) bool {
	return prefix == target || strings.HasPrefix(target, prefix+"/")
}

// effectiveRole 取 now 时点已生效的最新版本角色；未来生效的角色不参与。
func (s *Scorer) effectiveRole(user string, now time.Time) (RoleAssignment, bool) {
	var best RoleAssignment
	found := false
	for _, r := range s.roles {
		if r.User != user || r.EffectiveFrom.After(now) {
			continue
		}
		if !found || r.Version > best.Version {
			best, found = r, true
		}
	}
	return best, found
}

// wasOwner 判断用户在更早版本是否担任过负责人角色。
func (s *Scorer) wasOwner(user string, currentVersion int) bool {
	for _, r := range s.roles {
		if r.User != user || r.Version >= currentVersion {
			continue
		}
		if r.Role == "maintainer" || r.Role == "tech_lead" {
			return true
		}
	}
	return false
}

func (s *Scorer) roleScore(user string, now time.Time) (float64, int, bool) {
	role, ok := s.effectiveRole(user, now)
	if !ok {
		return 0.4, 0, false
	}
	weight := s.weights[role.Role]
	if weight == 0 {
		weight = 0.4
	}
	demoted := role.Role == "former_owner" && s.wasOwner(user, role.Version)
	if demoted {
		weight *= DemotionFactor
	}
	return weight, role.Version, demoted
}

func recencyWeight(lastCommit, now time.Time) float64 {
	days := now.Sub(lastCommit).Hours() / 24.0
	if days < 0 {
		days = 0
	}
	return math.Pow(0.5, days/commitHalfLifeDays)
}

// retentionConfidence 仅对存在校验记录的用户返回保留置信度。
func (s *Scorer) retentionConfidence(user string, now time.Time) (float64, bool) {
	for _, v := range s.verification {
		if v.User != user {
			continue
		}
		days := now.Sub(v.VerifiedAt).Hours() / 24.0
		if days < 0 {
			days = 0
		}
		freshness := math.Pow(0.5, days/365.0)
		stability := math.Min(1.0, float64(v.Snapshots)/5.0)
		return round3(0.6*freshness + 0.4*stability), true
	}
	return 0, false
}

func round3(v float64) float64 {
	return math.Round(v*1000) / 1000
}

// Score 计算指定目录的候选人，按综合分降序返回。
func (s *Scorer) Score(contribs []Contribution, target string) []Candidate {
	now := s.clock.Now()
	target = normalizePath(target)

	type agg struct {
		weightedCommits float64
		totalCommits    float64
		directCommits   float64
		lastCommit      time.Time
	}
	scores := map[string]*agg{}
	var totalWeighted float64

	for _, c := range contribs {
		p := normalizePath(c.Path)
		if !pathMatches(p, target) {
			continue
		}
		a := scores[c.User]
		if a == nil {
			a = &agg{}
			scores[c.User] = a
		}
		w := recencyWeight(c.LastCommitAt, now)
		weighted := c.Commits * w
		a.weightedCommits += weighted
		a.totalCommits += c.Commits
		if p == target {
			a.directCommits += c.Commits
		}
		if c.LastCommitAt.After(a.lastCommit) {
			a.lastCommit = c.LastCommitAt
		}
		totalWeighted += weighted
	}

	out := make([]Candidate, 0, len(scores))
	for user, a := range scores {
		commitScore := 0.0
		if totalWeighted > 0 {
			commitScore = a.weightedCommits / totalWeighted
		}
		directoryScore := 0.0
		if a.totalCommits > 0 {
			directoryScore = a.directCommits / a.totalCommits
		}
		roleW, roleVer, demoted := s.roleScore(user, now)
		retention, hasVer := s.retentionConfidence(user, now)

		cand := Candidate{
			User:            user,
			CommitScore:     round3(commitScore),
			DirectoryScore:  round3(directoryScore),
			RoleScore:       round3(roleW),
			Demoted:         demoted,
			RoleVersion:     roleVer,
			HasVerification: hasVer,
		}
		if hasVer {
			r := retention
			cand.Retention = &r
		}
		cand.Score = round3(0.5*commitScore + 0.3*directoryScore + 0.2*roleW)
		out = append(out, cand)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].User < out[j].User
	})
	return out
}
