package migrate

import (
	"fmt"
	"sort"
	"time"
)

// Edge 表示一条仓库依赖边：From 依赖 To。
type Edge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"` // repository
}

// BatchPlan 是一个依赖批次（拓扑层）的计划。
type BatchPlan struct {
	Index   int      `json:"index"`
	BatchID string   `json:"batchId"`
	Layer   int      `json:"layer"`
	RepoIDs []string `json:"repoIds"`
}

// RepoPlan 是单个仓库的迁移计划与预检结果。
type RepoPlan struct {
	ID                 string              `json:"id"`
	Name               string              `json:"name"`
	BatchIndex         int                 `json:"batchIndex"`
	Layer              int                 `json:"layer"`
	FromVersion        string              `json:"fromVersion"`
	ToVersion          string              `json:"toVersion"`
	DependsOn          []string            `json:"dependsOn"`
	AffectedRepos      []string            `json:"affectedRepos"`
	TargetPublished    bool                `json:"targetPublished"`
	ConstraintChecks   []ConstraintCheck   `json:"constraintChecks"`
	ConfirmationChecks []ConfirmationCheck `json:"confirmationChecks"`
	BuildPreview       *BuildResult        `json:"buildPreview,omitempty"`
	Blockers           []Blocker           `json:"blockers"`
}

// Plan 是依赖顺序与发布版本依赖的计算结果。
type Plan struct {
	RunID       string      `json:"runId"`
	Title       string      `json:"title"`
	GeneratedAt time.Time   `json:"generatedAt"`
	Batches     []BatchPlan `json:"batches"`
	Repos       []RepoPlan  `json:"repos"`
	Edges       []Edge      `json:"edges"`
	Blockers    []Blocker   `json:"blockers"`
}

// Planner 持有场景、图与 mock 索引，负责计算迁移计划。
type Planner struct {
	Manifest      *Manifest
	Graph         *Graph
	Builds        *BuildIndex
	Confirmations *ConfirmationIndex
	Clock         func() time.Time
}

// NewPlanner 构造计划器。
func NewPlanner(m *Manifest, builds *BuildIndex, confs *ConfirmationIndex) (*Planner, error) {
	g, err := BuildGraph(m.Repositories)
	if err != nil {
		return nil, err
	}
	return &Planner{Manifest: m, Graph: g, Builds: builds, Confirmations: confs, Clock: time.Now}, nil
}

// Compute 计算批次与每个仓库的预检结果。
func (p *Planner) Compute() *Plan {
	now := time.Now().UTC()
	layers := p.Graph.Layers()
	plan := &Plan{
		RunID:       p.Manifest.RunID,
		Title:       p.Manifest.Title,
		GeneratedAt: now,
	}

	for _, id := range sortedIDs(p.Graph.Repos) {
		for _, dep := range p.Graph.Dependencies(id) {
			plan.Edges = append(plan.Edges, Edge{From: id, To: dep, Kind: "repository"})
		}
	}

	// 计划态版本：所有仓库都迁移到目标版本。
	plannedVersions := map[string]string{}
	for id, r := range p.Graph.Repos {
		plannedVersions[id] = r.TargetVersion
	}

	repoBatch := map[string]int{}
	for layerIdx, ids := range layers {
		batchIndex := layerIdx + 1
		bp := BatchPlan{Index: batchIndex, BatchID: BatchID(batchIndex), Layer: layerIdx, RepoIDs: append([]string{}, ids...)}
		plan.Batches = append(plan.Batches, bp)
		for _, id := range ids {
			repoBatch[id] = batchIndex
		}
	}

	for _, id := range sortedIDs(p.Graph.Repos) {
		r := p.Graph.Repos[id]
		rp := RepoPlan{
			ID:            id,
			Name:          r.Name,
			BatchIndex:    repoBatch[id],
			Layer:         layerOf(layers, id),
			FromVersion:   r.CurrentVersion,
			ToVersion:     r.TargetVersion,
			DependsOn:     p.Graph.Dependencies(id),
			AffectedRepos: p.Graph.DirectDependents(id),
		}
		targetRel := FindRelease(r, r.TargetVersion)
		rp.TargetPublished = targetRel != nil && targetRel.Published
		if !rp.TargetPublished {
			rp.Blockers = append(rp.Blockers, Blocker{
				Code: CodeUnpublishedRelease, Severity: "error", Batch: rp.BatchIndex, Repo: id,
				Subject: r.TargetVersion, Message: fmt.Sprintf("目标版本 %s 未标记为已发布", r.TargetVersion),
			})
		}
		if targetRel != nil {
			rp.ConstraintChecks = EvaluateConstraints(*r, *targetRel, plannedVersions)
			for _, cc := range rp.ConstraintChecks {
				if !cc.Satisfied {
					rp.Blockers = append(rp.Blockers, Blocker{
						Code: CodeConstraintViolation, Severity: "error", Batch: rp.BatchIndex, Repo: id,
						Subject: cc.Repo,
						Message: fmt.Sprintf("%s@%s 要求 %s %s，计划版本为 %s", id, cc.Version, cc.Repo, cc.Require, cc.Actual),
					})
				}
			}
		}
		rp.ConfirmationChecks = EvaluateConfirmationGate(p.Graph, p.Confirmations, id, r.TargetVersion)
		for _, cc := range rp.ConfirmationChecks {
			if !cc.Confirmed {
				rp.Blockers = append(rp.Blockers, Blocker{
					Code: CodeUnconfirmedAffected, Severity: "warning", Batch: rp.BatchIndex, Repo: id,
					Subject:  cc.AffectedRepo,
					Message:  fmt.Sprintf("受影响仓库 %s 未确认 %s@%s，迁移时保留 %s", cc.AffectedRepo, id, r.TargetVersion, r.CurrentVersion),
					Evidence: "mock/confirmations.json",
				})
			}
		}
		if b := p.Builds.Lookup(id, r.TargetVersion); b != nil {
			preview := *b
			rp.BuildPreview = &preview
			if b.Result != BuildSuccess {
				rp.Blockers = append(rp.Blockers, Blocker{
					Code: CodeBuildFailed, Severity: "error", Batch: rp.BatchIndex, Repo: id,
					Subject: r.TargetVersion, Message: fmt.Sprintf("本地 mock 构建结果为 %s（%s）", b.Result, b.BuildID),
					Evidence: b.BuildID,
				})
			}
		} else {
			rp.Blockers = append(rp.Blockers, Blocker{
				Code: CodeBuildMissing, Severity: "warning", Batch: rp.BatchIndex, Repo: id,
				Subject: r.TargetVersion, Message: fmt.Sprintf("本地 mock 缺少 %s@%s 的构建结果", id, r.TargetVersion),
			})
		}
		plan.Repos = append(plan.Repos, rp)
		plan.Blockers = append(plan.Blockers, rp.Blockers...)
	}
	return plan
}

// RepoPlanByID 返回计划中仓库的预检结果。
func (p *Plan) RepoPlanByID(id string) *RepoPlan {
	for i := range p.Repos {
		if p.Repos[i].ID == id {
			return &p.Repos[i]
		}
	}
	return nil
}

// BatchID 生成批次归档 ID。
func BatchID(index int) string {
	return fmt.Sprintf("batch-%02d", index)
}

// FindRelease 在仓库发布列表中查找指定版本。
func FindRelease(r *Repository, version string) *Release {
	for i := range r.Releases {
		if r.Releases[i].Version == version {
			return &r.Releases[i]
		}
	}
	return nil
}

// EvaluateConstraints 用 versions 中的实际生效版本求值某发布版本的全部约束。
func EvaluateConstraints(r Repository, rel Release, versions map[string]string) []ConstraintCheck {
	checks := make([]ConstraintCheck, 0, len(rel.Requires))
	for _, c := range rel.Requires {
		actual := versions[c.Repo]
		ok, err := CheckConstraint(c.Require, actual)
		if err != nil || actual == "" {
			ok = false
			if actual == "" {
				actual = "<missing>"
			}
		}
		checks = append(checks, ConstraintCheck{
			Owner: r.ID, Version: rel.Version, Repo: c.Repo,
			Require: c.Require, Actual: actual, Satisfied: ok,
		})
	}
	return checks
}

// EvaluateConfirmationGate 检查 upstream 切换到 version 时，所有直接受影响
// （下游依赖）仓库是否都已确认；缺失记录或 confirmed=false 均视为未确认。
func EvaluateConfirmationGate(g *Graph, confs *ConfirmationIndex, upstream, version string) []ConfirmationCheck {
	affected := g.DirectDependents(upstream)
	out := make([]ConfirmationCheck, 0, len(affected))
	for _, dep := range affected {
		cc := ConfirmationCheck{AffectedRepo: dep, ForUpstream: upstream, ForVersion: version, Confirmed: false}
		if c := confs.Lookup(dep, upstream, version); c != nil {
			cc.Confirmed = c.Confirmed
			cc.ConfirmedBy = c.ConfirmedBy
			cc.Note = c.Note
		}
		out = append(out, cc)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].AffectedRepo < out[j].AffectedRepo })
	return out
}

func sortedIDs(m map[string]*Repository) []string {
	ids := make([]string, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func layerOf(layers [][]string, id string) int {
	for li, ids := range layers {
		for _, x := range ids {
			if x == id {
				return li
			}
		}
	}
	return -1
}
