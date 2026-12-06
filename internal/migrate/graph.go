package migrate

import (
	"fmt"
	"sort"
)

// Graph 是仓库依赖图：边 from -> dep 表示 from 依赖 dep，dep 必须先迁移。
type Graph struct {
	Repos map[string]*Repository
	// deps[id] = 该仓库声明依赖的仓库 ID 集合（去重、排序）
	deps map[string][]string
	// dependents[id] = 直接依赖 id 的仓库（受影响仓库）
	dependents map[string][]string
}

// BuildGraph 校验清单并构建依赖图。
func BuildGraph(repos []Repository) (*Graph, error) {
	g := &Graph{
		Repos:      map[string]*Repository{},
		deps:       map[string][]string{},
		dependents: map[string][]string{},
	}
	for i := range repos {
		r := &repos[i]
		if r.ID == "" {
			return nil, fmt.Errorf("存在缺少 id 的仓库（下标 %d）", i)
		}
		if _, dup := g.Repos[r.ID]; dup {
			return nil, fmt.Errorf("仓库 ID 重复: %s", r.ID)
		}
		g.Repos[r.ID] = r
	}
	for id, r := range g.Repos {
		seen := map[string]bool{}
		for _, dep := range r.DependsOn {
			if dep == id {
				return nil, fmt.Errorf("仓库 %s 不能依赖自身", id)
			}
			if _, ok := g.Repos[dep]; !ok {
				return nil, fmt.Errorf("仓库 %s 依赖了不存在的仓库 %s", id, dep)
			}
			if seen[dep] {
				continue
			}
			seen[dep] = true
			g.deps[id] = append(g.deps[id], dep)
			g.dependents[dep] = append(g.dependents[dep], id)
		}
		sort.Strings(g.deps[id])
	}
	for dep := range g.dependents {
		sort.Strings(g.dependents[dep])
	}
	if cycle := g.DetectCycle(); len(cycle) > 0 {
		return nil, fmt.Errorf("仓库依赖存在环: %s", stringsJoin(cycle, " -> "))
	}
	return g, nil
}

// DetectCycle 返回一条环上的路径（含首尾重复节点）；无环返回 nil。
func (g *Graph) DetectCycle() []string {
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := map[string]int{}
	stack := []string{}
	var dfs func(id string) []string
	dfs = func(id string) []string {
		color[id] = gray
		stack = append(stack, id)
		for _, dep := range g.deps[id] {
			switch color[dep] {
			case white:
				if cyc := dfs(dep); cyc != nil {
					return cyc
				}
			case gray:
				// 找到环：从栈中 dep 首次出现位置截取到当前。
				start := 0
				for i, n := range stack {
					if n == dep {
						start = i
						break
					}
				}
				cyc := append(append([]string{}, stack[start:]...), dep)
				return cyc
			}
		}
		stack = stack[:len(stack)-1]
		color[id] = black
		return nil
	}
	ids := make([]string, 0, len(g.Repos))
	for id := range g.Repos {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if color[id] == white {
			if cyc := dfs(id); cyc != nil {
				return cyc
			}
		}
	}
	return nil
}

// Layers 返回拓扑分层：layer 0 为无依赖仓库，其后每层依赖均在更早层。
// 同层仓库之间无依赖，可作为一个迁移批次；层内按 ID 排序保证确定性。
func (g *Graph) Layers() [][]string {
	layer := map[string]int{}
	var assign func(id string) int
	assign = func(id string) int {
		if l, ok := layer[id]; ok {
			return l
		}
		maxDep := -1
		for _, dep := range g.deps[id] {
			if l := assign(dep); l > maxDep {
				maxDep = l
			}
		}
		layer[id] = maxDep + 1
		return layer[id]
	}
	ids := make([]string, 0, len(g.Repos))
	for id := range g.Repos {
		ids = append(ids, id)
	}
	for _, id := range ids {
		assign(id)
	}
	maxLayer := 0
	for _, l := range layer {
		if l > maxLayer {
			maxLayer = l
		}
	}
	layers := make([][]string, maxLayer+1)
	for id, l := range layer {
		layers[l] = append(layers[l], id)
	}
	for i := range layers {
		sort.Strings(layers[i])
	}
	return layers
}

// DirectDependents 返回直接依赖 id 的仓库（即该版本切换的受影响仓库）。
func (g *Graph) DirectDependents(id string) []string {
	out := append([]string{}, g.dependents[id]...)
	sort.Strings(out)
	return out
}

// Dependencies 返回 id 声明的直接依赖。
func (g *Graph) Dependencies(id string) []string {
	return append([]string{}, g.deps[id]...)
}

func stringsJoin(items []string, sep string) string {
	out := ""
	for i, s := range items {
		if i > 0 {
			out += sep
		}
		out += s
	}
	return out
}
