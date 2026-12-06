// Package graph holds merge and validation rules for the editable node graph.
package graph

import (
	"fmt"

	"whiteboardgraph/internal/models"
)

// Validate produces explicit warnings for dangling connectors and cycles.
// Rejected edges and rejected nodes are excluded from the active graph.
func Validate(board *models.Board) []models.Warning {
	activeNodes := map[string]*models.Node{}
	for _, n := range board.Nodes {
		if n.Status != models.StatusRejected {
			activeNodes[n.ID] = n
		}
	}

	var warnings []models.Warning
	adj := map[string][]string{}

	for _, e := range board.Edges {
		if e.Status == models.StatusRejected {
			continue
		}
		var dangling []string
		if endpointBroken(activeNodes, e.From.NodeID) {
			dangling = append(dangling, e.From.NodeID)
		}
		if endpointBroken(activeNodes, e.To.NodeID) {
			dangling = append(dangling, e.To.NodeID)
		}
		if len(dangling) > 0 {
			warnings = append(warnings, models.Warning{
				Code:     "dangling_edge",
				Severity: "error",
				Message:  fmt.Sprintf("连线 %s 的端点不存在或已拒绝: %v", e.ID, dangling),
				EdgeIDs:  []string{e.ID},
				NodeIDs:  dangling,
			})
			continue
		}
		adj[e.From.NodeID] = append(adj[e.From.NodeID], e.To.NodeID)
	}

	for _, cycle := range findCycles(adj) {
		warnings = append(warnings, models.Warning{
			Code:     "cycle",
			Severity: "error",
			Message:  fmt.Sprintf("检测到循环依赖: %v", cycle),
			NodeIDs:  cycle,
		})
	}

	for _, n := range board.Nodes {
		if n.Stale && n.Status != models.StatusRejected {
			warnings = append(warnings, models.Warning{
				Code:     "stale_node",
				Severity: "warning",
				Message:  fmt.Sprintf("节点 %s 未在最近一次拍摄中出现", n.ID),
				NodeIDs:  []string{n.ID},
			})
		}
	}
	return warnings
}

func endpointBroken(active map[string]*models.Node, id string) bool {
	n, ok := active[id]
	return !ok || n.Stale
}

// findCycles returns simple node cycles using iterative DFS coloring.
func findCycles(adj map[string][]string) [][]string {
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := map[string]int{}
	var stack []string
	var cycles [][]string

	var visit func(node string)
	visit = func(node string) {
		color[node] = gray
		stack = append(stack, node)
		for _, next := range adj[node] {
			switch color[next] {
			case white:
				visit(next)
			case gray:
				idx := indexOf(stack, next)
				if idx >= 0 {
					cycle := append([]string{}, stack[idx:]...)
					cycle = append(cycle, next)
					cycles = append(cycles, cycle)
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[node] = black
	}

	for node := range adj {
		if color[node] == white {
			visit(node)
		}
	}
	return cycles
}

func indexOf(s []string, v string) int {
	for i, item := range s {
		if item == v {
			return i
		}
	}
	return -1
}
